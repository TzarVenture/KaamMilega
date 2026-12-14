package instant_work

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the decoders image.DecodeConfig uses
	_ "image/png"
	"io"
	"log"
	"net/http"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"
	"km-backend/internal/storage"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Proof of work (C02, C03): photos the worker takes at the booking's address. Each photo must be
// taken within arrivalRadiusM of the pin, from the arrival until an hour after the kaam ends. Files
// go to the private bucket; the hirer and that worker see them through short-lived links. The hirer
// gets one push per batch of photos added within a minute. Photos are deleted after 90 days.

const (
	maxPhotosPerJob   = 20
	maxPhotoBytes     = 5 << 20
	photoWindowAfter  = time.Hour        // photos can still be added this long after the end
	photoDeleteWindow = 10 * time.Minute // the worker can take a photo back this long after adding it
	photoPushGroup    = time.Minute      // photos added within this of the first share one push
	photoKeepFor      = 90 * 24 * time.Hour
	photoSweepBatch   = 50
	photoSweepEvery   = 10 * time.Minute // how often the background worker deletes a batch of old photos
	photoSweepBudget  = 20 * time.Second  // one sweep stops after this, inside the worker's 30-second run
	photoClockSkew    = 5 * time.Minute // phones whose clock runs a little fast
)

var (
	ErrPhotoWindowClosed     = apperr.New("INSTANT_PHOTO_WINDOW_CLOSED", "photos can be added from when you arrive until an hour after the kaam ends")
	ErrPhotoLimit            = apperr.New("INSTANT_PHOTO_LIMIT", fmt.Sprintf("a booking can have up to %d photos", maxPhotosPerJob))
	ErrPhotoTooBig           = apperr.New("INSTANT_PHOTO_TOO_BIG", "a photo can be up to 5 MB")
	ErrPhotoType             = apperr.New("INSTANT_PHOTO_TYPE", "only JPEG or PNG photos can be added")
	ErrPhotoLocationRequired = apperr.New("INSTANT_PHOTO_LOCATION_REQUIRED", "turn on location so the photo shows where it was taken")
	ErrPhotoTimeInvalid      = apperr.New("INSTANT_PHOTO_TIME_INVALID", "the photo's time isn't right. Check the phone's date and time")
	ErrPhotoNotFound         = apperr.New("INSTANT_PHOTO_NOT_FOUND", "photo not found")
	ErrPhotoDeleteTooLate    = apperr.New("INSTANT_PHOTO_DELETE_WINDOW_CLOSED", "a photo can only be removed within 10 minutes of adding it")
	ErrPhotosUnavailable     = apperr.New("INSTANT_PHOTOS_UNAVAILABLE", "photos can't be added right now. Please try again later")
)

// PhotoUpload is one photo from the worker's camera, with where and when it was taken
type PhotoUpload struct {
	File    io.Reader
	Lat     *float64
	Lng     *float64
	TakenAt *time.Time // the phone's time; now when the app doesn't send it
}

// JobPhoto is a photo as the hirer and the worker see it. URL works for storage.SignedLinkTTL;
// list the photos again for fresh links.
type JobPhoto struct {
	ID             primitive.ObjectID `json:"id"`
	JobID          primitive.ObjectID `json:"job_id"`
	WorkerID       primitive.ObjectID `json:"worker_id"`
	URL            string             `json:"url"`
	URLExpiresAt   time.Time          `json:"url_expires_at"`
	ContentType    string             `json:"content_type"`
	SizeBytes      int                `json:"size_bytes"`
	Lat            float64            `json:"lat"`
	Lng            float64            `json:"lng"`
	DistanceM      float64            `json:"distance_m"` // from the booking's pin
	TakenAt        time.Time          `json:"taken_at"`
	UploadedAt     time.Time          `json:"uploaded_at"`
	CanDelete      bool               `json:"can_delete"` // the worker who took it, within 10 minutes
	DeleteUntil    *time.Time         `json:"delete_until,omitempty"`
	storageKey     string
}

type photoRepository interface {
	CountJobPhotos(ctx context.Context, jobID primitive.ObjectID) (int, error)
	InsertJobPhoto(ctx context.Context, p *JobPhoto) error
	ListJobPhotos(ctx context.Context, jobID primitive.ObjectID, workerID *primitive.ObjectID) ([]JobPhoto, error)
	GetJobPhoto(ctx context.Context, jobID, photoID primitive.ObjectID) (*JobPhoto, error)
	DeleteRecentJobPhoto(ctx context.Context, jobID, photoID, workerID primitive.ObjectID, since time.Duration) (string, error)
	ClaimPhotoPushes(ctx context.Context, olderThan time.Duration) ([]photoBatch, error)
	PhotosOlderThan(ctx context.Context, age time.Duration, limit int) ([]JobPhoto, error)
	DeleteJobPhotos(ctx context.Context, ids []string) error
	WorkerHasPhotos(ctx context.Context, jobID, workerID primitive.ObjectID) (bool, error)
}

// photoBatch is the photos of one booking that one push tells the hirer about
type photoBatch struct {
	JobID    string
	WorkerID string
	Count    int
}

// photoWindowOpen says whether the worker on job can add photos at now: once they arrived (or
// started, for old apps that never sent the arrival), until an hour after the end
func photoWindowOpen(job *InstantJob, now time.Time) bool {
	switch job.Status {
	case JobStatusAccepted, JobStatusInProgress, JobStatusCompleted, JobStatusClosed:
	default:
		return false
	}
	if job.ArrivedAt == nil && job.StartedAt == nil {
		return false
	}
	if job.EndedAt != nil && now.After(job.EndedAt.Add(photoWindowAfter)) {
		return false
	}
	return true
}

// readPhoto reads up to 5 MB and says whether the bytes are a JPEG or a PNG, whatever the file is
// called or claims to be
func readPhoto(r io.Reader) ([]byte, string, error) {
	if r == nil {
		return nil, "", ErrPhotoType
	}
	data, err := io.ReadAll(io.LimitReader(r, maxPhotoBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxPhotoBytes {
		return nil, "", ErrPhotoTooBig
	}
	switch ct := http.DetectContentType(data); ct {
	case "image/jpeg", "image/png":
		// The bytes must also decode as that image, not just start like one
		if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && (format == "jpeg" || format == "png") {
			return data, ct, nil
		}
	}
	return nil, "", ErrPhotoType
}

// AddJobPhoto saves a photo the worker on the booking took at the address
func (s *InstantWorkServiceImpl) AddJobPhoto(ctx context.Context, workerID, jobID primitive.ObjectID, in PhotoUpload) (*JobPhoto, error) {
	if s.store == nil {
		return nil, ErrPhotosUnavailable
	}
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil || job.CandidateID == nil || *job.CandidateID != workerID {
		return nil, ErrJobNotFound
	}
	now := time.Now()
	if !photoWindowOpen(job, now) {
		return nil, ErrPhotoWindowClosed
	}
	hasGPS, err := position(in.Lat, in.Lng)
	if err != nil {
		return nil, err
	}
	if !hasGPS {
		return nil, ErrPhotoLocationRequired
	}
	taken := now
	if in.TakenAt != nil {
		taken = *in.TakenAt
		earliest := job.CreatedAt
		if job.MatchedAt != nil {
			earliest = *job.MatchedAt
		}
		if taken.After(now.Add(photoClockSkew)) || taken.Before(earliest.Add(-photoClockSkew)) {
			return nil, ErrPhotoTimeInvalid
		}
	}
	d := fromPin(job, *in.Lat, *in.Lng)
	if d > arrivalRadiusM {
		return nil, &TooFarError{DistanceM: d}
	}
	data, contentType, err := readPhoto(in.File)
	if err != nil {
		return nil, err
	}
	if n, err := s.repo.CountJobPhotos(ctx, jobID); err != nil {
		return nil, err
	} else if n >= maxPhotosPerJob {
		return nil, ErrPhotoLimit
	}

	p := &JobPhoto{
		ID: primitive.NewObjectID(), JobID: jobID, WorkerID: workerID, ContentType: contentType, SizeBytes: len(data),
		Lat: *in.Lat, Lng: *in.Lng, DistanceM: d, TakenAt: taken,
	}
	ext := ".jpg"
	if contentType == "image/png" {
		ext = ".png"
	}
	p.storageKey = "instant/jobs/" + jobID.Hex() + "/photos/" + p.ID.Hex() + ext
	if err := s.store.Put(ctx, storage.Private, storage.Object{
		Key: p.storageKey, Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: contentType,
		DownloadName: "booking-photo" + ext,
	}); err != nil {
		return nil, err
	}
	if err := s.tx.Run(ctx, func(ctx context.Context) error { return s.repo.InsertJobPhoto(ctx, p) }); err != nil {
		// The limit was reached by another upload at the same moment, or the save failed: the file goes
		if derr := s.store.Delete(context.WithoutCancel(ctx), storage.Private, p.storageKey); derr != nil {
			log.Printf("instant work: removing unsaved photo %s: %v", p.storageKey, derr)
		}
		return nil, err
	}
	s.withLinks(ctx, []*JobPhoto{p}, workerID, now)
	return p, nil
}

// ListJobPhotos is the photos of a booking, oldest first. The hirer sees all of them; a worker sees
// the ones they took. Anyone else gets ErrJobNotFound.
func (s *InstantWorkServiceImpl) ListJobPhotos(ctx context.Context, userID, jobID primitive.ObjectID) ([]JobPhoto, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	var only *primitive.ObjectID
	if job.RecruiterID != userID {
		isWorker := job.CandidateID != nil && *job.CandidateID == userID
		if !isWorker {
			// A worker who backed out still sees the photos they took
			took, err := s.repo.WorkerHasPhotos(ctx, jobID, userID)
			if err != nil {
				return nil, err
			}
			if !took {
				return nil, ErrJobNotFound
			}
		}
		only = &userID
	}
	photos, err := s.repo.ListJobPhotos(ctx, jobID, only)
	if err != nil {
		return nil, err
	}
	ptrs := make([]*JobPhoto, len(photos))
	for i := range photos {
		ptrs[i] = &photos[i]
	}
	s.withLinks(ctx, ptrs, userID, time.Now())
	return photos, nil
}

// withLinks gives each photo a short-lived link, and says whether viewer may still delete it
func (s *InstantWorkServiceImpl) withLinks(ctx context.Context, photos []*JobPhoto, viewer primitive.ObjectID, now time.Time) {
	for _, p := range photos {
		p.URL, p.URLExpiresAt = s.photoLink(ctx, p.storageKey, now)
		p.UploadedAt = p.UploadedAt.UTC()
		if p.UploadedAt.IsZero() {
			p.UploadedAt = now
		}
		until := p.UploadedAt.Add(photoDeleteWindow)
		if p.WorkerID == viewer && now.Before(until) {
			p.CanDelete, p.DeleteUntil = true, &until
		}
	}
}

// photoLink is a short-lived link to a photo file, or "" when the storage can't sign one
func (s *InstantWorkServiceImpl) photoLink(ctx context.Context, key string, now time.Time) (string, time.Time) {
	if s.store == nil || key == "" {
		return "", time.Time{}
	}
	url, err := s.store.SignedURL(ctx, key, "", false, storage.SignedLinkTTL)
	if err != nil {
		log.Printf("instant work: signing photo link: %v", err)
		return "", time.Time{}
	}
	return url, now.Add(storage.SignedLinkTTL)
}

// DeleteJobPhoto lets the worker who took a photo remove it within 10 minutes. Anyone else gets
// ErrPhotoNotFound.
func (s *InstantWorkServiceImpl) DeleteJobPhoto(ctx context.Context, workerID, jobID, photoID primitive.ObjectID) error {
	key, err := s.repo.DeleteRecentJobPhoto(ctx, jobID, photoID, workerID, photoDeleteWindow)
	if err != nil {
		return err
	}
	if key == "" {
		p, err := s.repo.GetJobPhoto(ctx, jobID, photoID)
		if err != nil {
			return err
		}
		if p != nil && p.WorkerID == workerID {
			return ErrPhotoDeleteTooLate
		}
		return ErrPhotoNotFound
	}
	if s.store != nil {
		if err := s.store.Delete(ctx, storage.Private, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
			log.Printf("instant work: deleting photo file %s: %v", key, err)
		}
	}
	return nil
}

// SendPhotoPushes tells hirers about new photos: once the first unannounced photo of a booking is a
// minute old, one push covers every photo added since. The background worker runs it every few
// seconds. It returns the number of pushes sent.
func (s *InstantWorkServiceImpl) SendPhotoPushes(ctx context.Context) (int, error) {
	batches, err := s.repo.ClaimPhotoPushes(ctx, photoPushGroup)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, b := range batches {
		job, err := s.repo.GetJobByID(ctx, database.OID(b.JobID))
		if err != nil || job == nil {
			continue
		}
		name := "Your worker"
		if job.CandidateID != nil && job.CandidateID.Hex() == b.WorkerID && job.CandidateName != "" {
			name = firstName(job.CandidateName)
		}
		what := fmt.Sprintf("added %d photos", b.Count)
		if b.Count == 1 {
			what = "added a photo"
		}
		worker := database.OID(b.WorkerID)
		s.notify(notification.CreateNotificationRequest{
			UserID:   job.RecruiterID,
			ActorID:  &worker,
			Type:     "instant_job_photos_added",
			Category: notification.CategoryJobs,
			Title:    "New photos of your booking",
			Message:  fmt.Sprintf("%s %s to your %s booking. Tap to see them.", name, what, s.skillLabel(ctx, job.Skill)),
			Link:     "/instant-milega",
			Metadata: map[string]interface{}{"job_id": job.ID.Hex(), "screen": "booking_photos", "photo_count": b.Count},
		})
		sent++
	}
	return sent, nil
}

// SweepOldPhotos deletes photos older than 90 days, a batch at a time until none are left or
// photoSweepBudget runs out, the file first and then the row. A file that can't be deleted keeps
// its row, so the next sweep tries again.
func (s *InstantWorkServiceImpl) SweepOldPhotos(ctx context.Context) (int, error) {
	if s.store == nil {
		return 0, nil
	}
	total, start := 0, time.Now()
	for time.Since(start) < photoSweepBudget {
		n, err := s.sweepPhotoBatch(ctx)
		total += n
		// A short batch (or one with files that wouldn't delete) means nothing more to do now
		if err != nil || n < photoSweepBatch {
			return total, err
		}
	}
	return total, nil
}

// sweepPhotoBatch deletes one batch of old photos and says how many went
func (s *InstantWorkServiceImpl) sweepPhotoBatch(ctx context.Context) (int, error) {
	old, err := s.repo.PhotosOlderThan(ctx, photoKeepFor, photoSweepBatch)
	if err != nil {
		return 0, err
	}
	gone := make([]string, 0, len(old))
	for _, p := range old {
		if err := s.store.Delete(ctx, storage.Private, p.storageKey); err != nil && !errors.Is(err, storage.ErrNotFound) {
			log.Printf("instant work: deleting old photo %s: %v", p.storageKey, err)
			continue
		}
		gone = append(gone, p.ID.Hex())
	}
	if len(gone) == 0 {
		return 0, nil
	}
	if err := s.repo.DeleteJobPhotos(ctx, gone); err != nil {
		return 0, err
	}
	return len(gone), nil
}

// addPhotoCount puts the number of photos on the hirer's view of a booking
func (s *InstantWorkServiceImpl) addPhotoCount(ctx context.Context, job *InstantJob) {
	if job == nil || job.Status == JobStatusScheduled {
		return
	}
	n, err := s.repo.CountJobPhotos(ctx, job.ID)
	if err != nil {
		return
	}
	job.PhotoCount = &n
}

// ---------------------------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------------------------

type photoRow struct {
	ID          string
	JobID       string
	WorkerID    string
	StorageKey  string
	ContentType string
	SizeBytes   int
	Lat         float64
	Lng         float64
	DistanceM   float64
	TakenAt     time.Time
	CreatedAt   time.Time
}

const photoColumns = `id, job_id, worker_id, storage_key, content_type, size_bytes, lat, lng, distance_m, taken_at, created_at`

func (p photoRow) toDomain() JobPhoto {
	return JobPhoto{
		ID: database.OID(p.ID), JobID: database.OID(p.JobID), WorkerID: database.OID(p.WorkerID),
		storageKey: p.StorageKey, ContentType: p.ContentType, SizeBytes: p.SizeBytes, Lat: p.Lat, Lng: p.Lng,
		DistanceM: p.DistanceM, TakenAt: p.TakenAt, UploadedAt: p.CreatedAt,
	}
}

func (r *InstantWorkRepositoryImpl) photosQuery(ctx context.Context, sql string, args ...interface{}) ([]JobPhoto, error) {
	var rows []photoRow
	if err := r.conn(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]JobPhoto, len(rows))
	for i, row := range rows {
		out[i] = row.toDomain()
	}
	return out, nil
}

func (r *InstantWorkRepositoryImpl) CountJobPhotos(ctx context.Context, jobID primitive.ObjectID) (int, error) {
	var n int
	err := r.conn(ctx).Raw(`SELECT count(*) FROM instant_job_photos WHERE job_id = ?`, jobID.Hex()).Scan(&n).Error
	return n, err
}

// InsertJobPhoto saves the photo unless the booking already has 20. The booking's row is locked
// first, so uploads at the same moment are counted one after another. Run it in a transaction:
// the count is a separate statement so it sees photos saved while this one waited for the lock.
func (r *InstantWorkRepositoryImpl) InsertJobPhoto(ctx context.Context, p *JobPhoto) error {
	db := r.conn(ctx)
	var locked []string
	if err := db.Raw(`SELECT id FROM instant_jobs WHERE id = ? FOR UPDATE`, p.JobID.Hex()).Scan(&locked).Error; err != nil {
		return err
	}
	if len(locked) == 0 {
		return ErrJobNotFound
	}
	var added []time.Time
	err := db.Raw(`INSERT INTO instant_job_photos (id, job_id, worker_id, storage_key, content_type, size_bytes, lat, lng, distance_m, taken_at)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		WHERE (SELECT count(*) FROM instant_job_photos WHERE job_id = ?) < ?
		RETURNING created_at`,
		p.ID.Hex(), p.JobID.Hex(), p.WorkerID.Hex(), p.storageKey, p.ContentType, p.SizeBytes, p.Lat, p.Lng, p.DistanceM,
		p.TakenAt, p.JobID.Hex(), maxPhotosPerJob).Scan(&added).Error
	if err != nil {
		return err
	}
	if len(added) == 0 {
		return ErrPhotoLimit
	}
	p.UploadedAt = added[0]
	return nil
}

func (r *InstantWorkRepositoryImpl) ListJobPhotos(ctx context.Context, jobID primitive.ObjectID, workerID *primitive.ObjectID) ([]JobPhoto, error) {
	if workerID != nil {
		return r.photosQuery(ctx, `SELECT `+photoColumns+` FROM instant_job_photos WHERE job_id = ? AND worker_id = ?
			ORDER BY created_at, id`, jobID.Hex(), workerID.Hex())
	}
	return r.photosQuery(ctx, `SELECT `+photoColumns+` FROM instant_job_photos WHERE job_id = ? ORDER BY created_at, id`, jobID.Hex())
}

func (r *InstantWorkRepositoryImpl) GetJobPhoto(ctx context.Context, jobID, photoID primitive.ObjectID) (*JobPhoto, error) {
	photos, err := r.photosQuery(ctx, `SELECT `+photoColumns+` FROM instant_job_photos WHERE id = ? AND job_id = ?`, photoID.Hex(), jobID.Hex())
	if err != nil || len(photos) == 0 {
		return nil, err
	}
	return &photos[0], nil
}

func (r *InstantWorkRepositoryImpl) WorkerHasPhotos(ctx context.Context, jobID, workerID primitive.ObjectID) (bool, error) {
	var n int
	err := r.conn(ctx).Raw(`SELECT count(*) FROM instant_job_photos WHERE job_id = ? AND worker_id = ?`, jobID.Hex(), workerID.Hex()).Scan(&n).Error
	return n > 0, err
}

// DeleteRecentJobPhoto deletes the worker's photo if they added it within since, returning its
// file's key ("" when nothing was deleted)
func (r *InstantWorkRepositoryImpl) DeleteRecentJobPhoto(ctx context.Context, jobID, photoID, workerID primitive.ObjectID, since time.Duration) (string, error) {
	var keys []string
	err := r.conn(ctx).Raw(`DELETE FROM instant_job_photos WHERE id = ? AND job_id = ? AND worker_id = ? AND created_at > now() - ?::interval
		RETURNING storage_key`, photoID.Hex(), jobID.Hex(), workerID.Hex(), interval(since)).Scan(&keys).Error
	if err != nil || len(keys) == 0 {
		return "", err
	}
	return keys[0], nil
}

// ClaimPhotoPushes marks as announced the photos of every booking whose first unannounced photo is
// older than olderThan, and returns them per booking and worker. A photo is only ever claimed once.
func (r *InstantWorkRepositoryImpl) ClaimPhotoPushes(ctx context.Context, olderThan time.Duration) ([]photoBatch, error) {
	var out []photoBatch
	err := r.conn(ctx).Raw(`WITH due AS (
			SELECT job_id FROM instant_job_photos WHERE notified_at IS NULL
			GROUP BY job_id HAVING min(created_at) <= now() - ?::interval LIMIT 100
		), claimed AS (
			UPDATE instant_job_photos p SET notified_at = now() FROM due
			WHERE p.job_id = due.job_id AND p.notified_at IS NULL
			RETURNING p.job_id, p.worker_id
		)
		SELECT job_id, worker_id, count(*) AS count FROM claimed GROUP BY job_id, worker_id ORDER BY job_id`,
		interval(olderThan)).Scan(&out).Error
	return out, err
}

func (r *InstantWorkRepositoryImpl) PhotosOlderThan(ctx context.Context, age time.Duration, limit int) ([]JobPhoto, error) {
	return r.photosQuery(ctx, `SELECT `+photoColumns+` FROM instant_job_photos WHERE created_at < now() - ?::interval
		ORDER BY created_at LIMIT ?`, interval(age), limit)
}

func (r *InstantWorkRepositoryImpl) DeleteJobPhotos(ctx context.Context, ids []string) error {
	return r.conn(ctx).Exec(`DELETE FROM instant_job_photos WHERE id IN ?`, ids).Error
}
