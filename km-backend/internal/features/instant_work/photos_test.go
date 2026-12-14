package instant_work

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"km-backend/internal/features/notification"
	"km-backend/internal/storage"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// memStore is the storage driver for tests: it keeps files in memory and says where each went
type memStore struct {
	storage.Storage
	mu      sync.Mutex
	files   map[string]storage.Visibility
	deleted []string
}

func newMemStore() *memStore { return &memStore{files: map[string]storage.Visibility{}} }

func (m *memStore) Put(_ context.Context, vis storage.Visibility, obj storage.Object) error {
	if _, err := io.Copy(io.Discard, obj.Body); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[obj.Key] = vis
	return nil
}

func (m *memStore) Delete(_ context.Context, _ storage.Visibility, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, key)
	m.deleted = append(m.deleted, key)
	return nil
}

func (m *memStore) SignedURL(_ context.Context, key, _ string, _ bool, ttl time.Duration) (string, error) {
	return "https://signed.test/" + key + "?ttl=" + ttl.String(), nil
}

func (m *memStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.files)
}

var (
	jpegBytes = encodedImage(jpeg.Encode)
	pngBytes  = encodedImage(func(w io.Writer, m image.Image, _ *jpeg.Options) error { return png.Encode(w, m) })
)

// photo is an upload taken at (lat, lng) just now
func photo(body []byte, lat, lng float64) PhotoUpload {
	return PhotoUpload{File: bytes.NewReader(body), Lat: &lat, Lng: &lng}
}

// arrivedJob is a booking whose worker has arrived at the pin, with photos going to a memStore
func (e *env) arrivedJob(t *testing.T) (job *InstantJob, worker primitive.ObjectID, store *memStore) {
	t.Helper()
	store = newMemStore()
	e.svc.store = store
	job, worker = e.acceptedJob(t)
	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID, at(19.0705, 72.87)); err != nil {
		t.Fatal(err)
	}
	return job, worker, store
}

// The worker adds photos at the address from arrival on: each is checked for its place, file type
// and size, kept privately, and listed for the hirer with a short-lived link
func TestWorkerAddsPhotosAtTheAddress(t *testing.T) {
	e := setup(t)
	store := newMemStore()
	e.svc.store = store
	job, worker := e.acceptedJob(t)

	// Not before arriving
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); !errors.Is(err, ErrPhotoWindowClosed) {
		t.Fatalf("before arrival: %v", err)
	}
	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID, at(19.0705, 72.87)); err != nil {
		t.Fatal(err)
	}

	// Taken 890 m away
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.078, 72.87)); !errors.Is(err, ErrTooFar) {
		t.Fatalf("too far: %v", err)
	}
	// No position
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, PhotoUpload{File: bytes.NewReader(jpegBytes)}); !errors.Is(err, ErrPhotoLocationRequired) {
		t.Fatalf("no position: %v", err)
	}
	// Not a photo, whatever it is called
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo([]byte("<html><script>alert(1)</script></html>"), 19.07, 72.87)); !errors.Is(err, ErrPhotoType) {
		t.Fatalf("html: %v", err)
	}
	gif := append([]byte("GIF89a"), make([]byte, 100)...)
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(gif, 19.07, 72.87)); !errors.Is(err, ErrPhotoType) {
		t.Fatalf("gif: %v", err)
	}
	// Over 5 MB
	big := append(append([]byte{}, jpegBytes...), make([]byte, 5<<20)...)
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(big, 19.07, 72.87)); !errors.Is(err, ErrPhotoTooBig) {
		t.Fatalf("6 MB: %v", err)
	}
	// Taken in the future
	future := time.Now().Add(time.Hour)
	p := photo(jpegBytes, 19.07, 72.87)
	p.TakenAt = &future
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, p); !errors.Is(err, ErrPhotoTimeInvalid) {
		t.Fatalf("future: %v", err)
	}
	if store.count() != 0 {
		t.Fatalf("refused photos were stored: %d", store.count())
	}

	taken := time.Now().Add(-time.Minute).Truncate(time.Second)
	p = photo(jpegBytes, 19.0703, 72.8701)
	p.TakenAt = &taken
	added, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, p)
	if err != nil {
		t.Fatal(err)
	}
	if !added.TakenAt.Equal(taken) || added.Lat != 19.0703 || added.DistanceM < 20 || added.DistanceM > 50 || !strings.HasPrefix(added.URL, "https://signed.test/") {
		t.Fatalf("added: %+v", added)
	}
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(pngBytes, 19.07, 72.87)); err != nil {
		t.Fatalf("png: %v", err)
	}
	for key, vis := range store.files {
		if vis != storage.Private || !strings.Contains(key, job.ID.Hex()) {
			t.Fatalf("stored %s in %s", key, vis)
		}
	}

	// The hirer sees both, oldest first, and the count on the booking
	list, err := e.svc.ListJobPhotos(e.ctx, job.RecruiterID, job.ID)
	if err != nil || len(list) != 2 || list[0].ID != added.ID || list[1].ContentType != "image/png" {
		t.Fatalf("hirer's list: %v %+v", err, list)
	}
	if list[0].CanDelete {
		t.Fatal("the hirer can't delete the worker's photos")
	}
	hired, _ := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
	if hired.PhotoCount == nil || *hired.PhotoCount != 2 {
		t.Fatalf("photo_count: %v", hired.PhotoCount)
	}
	// Strangers and other workers see nothing, not even that the booking exists
	for _, who := range []primitive.ObjectID{primitive.NewObjectID()} {
		if _, err := e.svc.ListJobPhotos(e.ctx, who, job.ID); !errors.Is(err, ErrJobNotFound) {
			t.Fatalf("stranger: %v", err)
		}
		if _, err := e.svc.AddJobPhoto(e.ctx, who, job.ID, photo(jpegBytes, 19.07, 72.87)); !errors.Is(err, ErrJobNotFound) {
			t.Fatalf("stranger adding: %v", err)
		}
	}
	// The hirer can't add photos as if they were the worker
	if _, err := e.svc.AddJobPhoto(e.ctx, job.RecruiterID, job.ID, photo(jpegBytes, 19.07, 72.87)); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("hirer adding: %v", err)
	}
}

// Photos can be added until an hour after the kaam ends, and not on a cancelled booking
func TestPhotoWindowClosesAnHourAfterTheEnd(t *testing.T) {
	e := setup(t)
	e.svc.store = newMemStore()
	job, worker := e.finishedJob(t, false)
	// An old app never sent the arrival, but the start code shows the worker was there
	e.exec(t, `UPDATE instant_jobs SET ended_at = now() - interval '59 minutes' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
		t.Fatalf("59 minutes after: %v", err)
	}
	e.exec(t, `UPDATE instant_jobs SET ended_at = now() - interval '61 minutes' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); !errors.Is(err, ErrPhotoWindowClosed) {
		t.Fatalf("61 minutes after: %v", err)
	}
	// The worker still sees their photos afterwards
	if list, err := e.svc.ListJobPhotos(e.ctx, worker, job.ID); err != nil || len(list) != 1 {
		t.Fatalf("worker's list: %v %d", err, len(list))
	}

	cancelled, w2, _ := e.arrivedJob(t)
	e.exec(t, `UPDATE instant_jobs SET status = 'CANCELLED', cancelled_at = now() WHERE id = ?`, cancelled.ID.Hex())
	if _, err := e.svc.AddJobPhoto(e.ctx, w2, cancelled.ID, photo(jpegBytes, 19.07, 72.87)); !errors.Is(err, ErrPhotoWindowClosed) {
		t.Fatalf("cancelled: %v", err)
	}
}

// A booking holds at most 20 photos, even when the app sends several at once
func TestTwentyPhotosPerBooking(t *testing.T) {
	e := setup(t)
	job, worker, store := e.arrivedJob(t)
	e.exec(t, `INSERT INTO instant_job_photos (id, job_id, worker_id, storage_key, content_type, size_bytes, lat, lng, distance_m, taken_at)
		SELECT substr(md5(random()::text), 1, 24), ?, ?, 'k' || g, 'image/jpeg', 10, 19.07, 72.87, 0, now() FROM generate_series(1, 17) g`,
		job.ID.Hex(), worker.Hex())

	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	ok, full := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrPhotoLimit):
			full++
		default:
			t.Fatal(err)
		}
	}
	if ok != 3 || full != 2 {
		t.Fatalf("added %d, refused %d", ok, full)
	}
	if store.count() != 3 {
		t.Fatalf("refused uploads left files behind: %d stored", store.count())
	}
}

// The worker can take back a photo within 10 minutes; nobody else can
func TestWorkerDeletesOwnPhotoWithinTenMinutes(t *testing.T) {
	e := setup(t)
	job, worker, store := e.arrivedJob(t)
	first, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
	if err != nil {
		t.Fatal(err)
	}
	second, _ := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
	if list, _ := e.svc.ListJobPhotos(e.ctx, worker, job.ID); len(list) != 2 || !list[0].CanDelete {
		t.Fatalf("worker's list: %+v", list)
	}

	if err := e.svc.DeleteJobPhoto(e.ctx, job.RecruiterID, job.ID, first.ID); !errors.Is(err, ErrPhotoNotFound) {
		t.Fatalf("hirer deleting: %v", err)
	}
	if err := e.svc.DeleteJobPhoto(e.ctx, worker, job.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 || store.count() != 1 {
		t.Fatalf("file not deleted: %v", store.deleted)
	}
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '11 minutes' WHERE id = ?`, second.ID.Hex())
	if err := e.svc.DeleteJobPhoto(e.ctx, worker, job.ID, second.ID); !errors.Is(err, ErrPhotoDeleteTooLate) {
		t.Fatalf("after 11 minutes: %v", err)
	}
	if list, _ := e.svc.ListJobPhotos(e.ctx, job.RecruiterID, job.ID); len(list) != 1 || list[0].CanDelete {
		t.Fatalf("hirer's list after: %+v", list)
	}
}

// A worker who backs out keeps seeing their own photos; the next worker on the booking doesn't
// see them, and the hirer sees everyone's
func TestPhotosBelongToTheWorkerWhoTookThem(t *testing.T) {
	e := setup(t)
	job, first, _ := e.arrivedJob(t)
	if _, err := e.svc.AddJobPhoto(e.ctx, first, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.WithdrawJob(e.ctx, first, job.ID); err != nil {
		t.Fatal(err)
	}
	second := primitive.NewObjectID()
	e.passWithCredits(t, second, passQuota)
	e.exec(t, `UPDATE instant_jobs SET offer_mode = 'open', offered_to = NULL WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.ClaimSpotGig(e.ctx, second, job.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := e.svc.ListJobPhotos(e.ctx, second, job.ID); err != nil || len(list) != 0 {
		t.Fatalf("next worker: %v %+v", err, list)
	}
	if list, err := e.svc.ListJobPhotos(e.ctx, first, job.ID); err != nil || len(list) != 1 {
		t.Fatalf("worker who left: %v %+v", err, list)
	}
	if list, _ := e.svc.ListJobPhotos(e.ctx, job.RecruiterID, job.ID); len(list) != 1 {
		t.Fatalf("hirer: %+v", list)
	}
}

// Photos added within a minute of each other reach the hirer as one push that opens them
func TestPhotoPushesAreGrouped(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	job, worker, _ := e.arrivedJob(t)
	pushes.next(t, "instant_job_arrived")
	for i := 0; i < 3; i++ {
		if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := e.svc.SendPhotoPushes(e.ctx); err != nil || n != 0 {
		t.Fatalf("within the minute: %d %v", n, err)
	}
	e.exec(t, `UPDATE instant_job_photos SET created_at = created_at - interval '61 seconds' WHERE job_id = ?`, job.ID.Hex())
	if n, err := e.svc.SendPhotoPushes(e.ctx); err != nil || n != 1 {
		t.Fatalf("after the minute: %d %v", n, err)
	}
	push := pushes.next(t, "instant_job_photos_added")
	if push.UserID != job.RecruiterID || !strings.Contains(push.Message, "Ramesh added 3 photos") ||
		push.Metadata["job_id"] != job.ID.Hex() || push.Metadata["screen"] != "booking_photos" || push.Metadata["photo_count"] != 3 {
		t.Fatalf("push: %+v", push)
	}
	if n, _ := e.svc.SendPhotoPushes(e.ctx); n != 0 {
		t.Fatalf("sent twice: %d", n)
	}

	// One more later is its own push, in the singular
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '61 seconds' WHERE notified_at IS NULL`)
	if n, _ := e.svc.SendPhotoPushes(e.ctx); n != 1 {
		t.Fatal("no push for the later photo")
	}
	if push := pushes.next(t, "instant_job_photos_added"); !strings.Contains(push.Message, "added a photo") {
		t.Fatalf("singular: %q", push.Message)
	}
}

// Photos are deleted 90 days after they were added, file and all
func TestOldPhotosSweptAfterNinetyDays(t *testing.T) {
	e := setup(t)
	job, worker, store := e.arrivedJob(t)
	old, _ := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
	recent, _ := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '91 days' WHERE id = ?`, old.ID.Hex())
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '89 days' WHERE id = ?`, recent.ID.Hex())

	n, err := e.svc.SweepOldPhotos(e.ctx)
	if err != nil || n != 1 {
		t.Fatalf("swept %d: %v", n, err)
	}
	if len(store.deleted) != 1 || !strings.Contains(store.deleted[0], old.ID.Hex()) {
		t.Fatalf("files deleted: %v", store.deleted)
	}
	list, _ := e.svc.ListJobPhotos(e.ctx, job.RecruiterID, job.ID)
	if len(list) != 1 || list[0].ID != recent.ID {
		t.Fatalf("left: %+v", list)
	}
	if n, _ := e.svc.SweepOldPhotos(e.ctx); n != 0 {
		t.Fatalf("second sweep: %d", n)
	}
}

// A file that only starts like a JPEG isn't a photo
func TestPhotoMustBeARealImage(t *testing.T) {
	e := setup(t)
	job, worker, store := e.arrivedJob(t)
	fake := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("<html><script>alert(1)</script></html>")...)
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(fake, 19.07, 72.87)); !errors.Is(err, ErrPhotoType) {
		t.Fatalf("polyglot: %v", err)
	}
	if store.count() != 0 {
		t.Fatal("stored")
	}
}

// The hirer still sees how many photos there are after the worker who took them backs out
func TestPhotoCountAfterWorkerWithdraws(t *testing.T) {
	e := setup(t)
	job, worker, _ := e.arrivedJob(t)
	if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.WithdrawJob(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, err := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
	if err != nil || hired.PhotoCount == nil || *hired.PhotoCount != 1 {
		t.Fatalf("photo_count: %v %v", err, hired.PhotoCount)
	}
}

// One sweep clears more than one batch when many photos are due
func TestSweepClearsSeveralBatches(t *testing.T) {
	e := setup(t)
	job, worker, _ := e.arrivedJob(t)
	e.exec(t, `INSERT INTO instant_job_photos (id, job_id, worker_id, storage_key, content_type, size_bytes, lat, lng, distance_m, taken_at, created_at)
		SELECT substr(md5(random()::text), 1, 24), ?, ?, 'k' || g, 'image/jpeg', 10, 19.07, 72.87, 0, now(), now() - interval '100 days'
		FROM generate_series(1, 120) g`, job.ID.Hex(), worker.Hex())
	if n, err := e.svc.SweepOldPhotos(e.ctx); err != nil || n != 120 {
		t.Fatalf("swept %d: %v", n, err)
	}
}

// encodedImage is a small real image in the format enc writes
func encodedImage(enc func(io.Writer, image.Image, *jpeg.Options) error) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	if err := enc(&buf, img, nil); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
