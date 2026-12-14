package instant_work

import (
	"context"
	"time"

	"km-backend/internal/common/money"
	"km-backend/internal/database"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Offer modes of a booking that is still looking for a worker
const (
	offerModeQueue = "queue" // offered to one worker at a time
	offerModeOpen  = "open"  // any nearby free worker can accept
)

// offerVisibleTo is the condition for a worker (the one ? argument) to see and accept a booking:
// it is open to everyone, or it is offered to them and their 60 seconds haven't run out
const offerVisibleTo = `(offer_mode = 'open' OR (offered_to = ? AND offer_expires_at > now()))`

// groupPlaceFree, on an instant_jobs row, is true unless the worker (the ? twice) already holds,
// or walked away from, another place in the same booking for several workers (G10)
const groupPlaceFree = `(group_id IS NULL OR NOT EXISTS (SELECT 1 FROM instant_jobs g
	WHERE g.group_id = instant_jobs.group_id AND g.id <> instant_jobs.id AND (g.candidate_id = ?
	  OR EXISTS (SELECT 1 FROM instant_job_offers o WHERE o.job_id = g.id AND o.worker_id = ? AND o.outcome = 'worker_cancelled'))))`

// groupHex is the booking's group id, or nil for a one-worker booking
func groupHex(job *InstantJob) *string {
	if job.GroupID == nil {
		return nil
	}
	hex := job.GroupID.Hex()
	return &hex
}

func offerModeOrOpen(mode string) string {
	if mode == offerModeQueue {
		return offerModeQueue
	}
	return offerModeOpen
}

// radiusMetres keeps a stored search radius between 1 and 10 km (5 km when unset)
func radiusMetres(m int) int {
	if m <= 0 {
		return int(defaultRadiusKm * 1000)
	}
	return int(radiusOrDefault(float64(m)/1000) * 1000)
}

// DueQueuedJobs lists bookings in the one-at-a-time stage whose offer has run out, or that have
// no offer yet. Oldest first, so nobody waits behind newer bookings.
func (r *InstantWorkRepositoryImpl) DueQueuedJobs(ctx context.Context, limit int) ([]primitive.ObjectID, error) {
	var ids []string
	err := r.conn(ctx).Raw(`SELECT id FROM instant_jobs
		WHERE status = ? AND offer_mode = ? AND expires_at > now()
		  AND (offered_to IS NULL OR offer_expires_at <= now())
		ORDER BY created_at, id LIMIT ?`, string(JobStatusDispatching), offerModeQueue, limit).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	out := make([]primitive.ObjectID, 0, len(ids))
	for _, id := range ids {
		out = append(out, database.OID(id))
	}
	return out, nil
}

// LockQueuedJob locks a booking in the one-at-a-time stage for the rest of the transaction. It
// returns nil when the booking has moved on, or when another server is handling it right now.
func (r *InstantWorkRepositoryImpl) LockQueuedJob(ctx context.Context, jobID primitive.ObjectID) (*InstantJob, error) {
	return r.jobQuery(ctx, `SELECT `+jobColumns+` FROM instant_jobs
		WHERE id = ? AND status = ? AND offer_mode = ? AND expires_at > now()
		FOR UPDATE SKIP LOCKED`, jobID.Hex(), string(JobStatusDispatching), offerModeQueue)
}

// preferredHex is the worker a Book again booking asks first, or nil (no one is preferred)
func preferredHex(job *InstantJob) *string {
	if job.PreferredWorkerID == nil {
		return nil
	}
	hex := job.PreferredWorkerID.Hex()
	return &hex
}

// NextOfferWorker picks who gets the booking next. A Book again booking asks the worker of the old
// booking first, when they pass the same checks; otherwise: a free worker with a pass and credits, seen in
// the last 5 minutes, with the service, inside the hirer's radius, not offered this booking
// before and not holding another live offer. Nearest first; workers rated below 3 go last.
// Unrated (new) workers count as good, so they get work too.
func (r *InstantWorkRepositoryImpl) NextOfferWorker(ctx context.Context, job *InstantJob) (*NearbyCandidateResult, error) {
	lng, lat := pointArgs(job.Location)
	var rows []workerRow
	err := r.conn(ctx).Raw(`SELECT `+workerColumns+`, ST_Distance(w.location, `+point+`) AS distance_meters
		FROM instant_workers w
		WHERE w.is_free_now AND w.quota_remaining >= ? AND w.pass_expires_at > now() AND w.last_ping_at >= ?
		  AND w.location IS NOT NULL AND ST_DWithin(w.location, `+point+`, ?)
		  AND lower(w.active_skill) = lower(?) AND w.user_id <> ?
		  AND NOT EXISTS (SELECT 1 FROM instant_job_offers o WHERE o.job_id = ? AND o.worker_id = w.user_id)
		  AND NOT EXISTS (SELECT 1 FROM instant_jobs j WHERE j.offered_to = w.user_id AND j.status = ?
		                  AND j.offer_expires_at > now() AND j.id <> ?)
		  AND NOT EXISTS (SELECT 1 FROM instant_jobs g WHERE g.group_id = ? AND (g.candidate_id = w.user_id
		                  OR EXISTS (SELECT 1 FROM instant_job_offers o WHERE o.job_id = g.id AND o.worker_id = w.user_id)))
		ORDER BY coalesce(w.user_id = ?, false) DESC, (w.rating > 0 AND w.rating < 3), distance_meters, w.id
		LIMIT 1`,
		lng, lat, creditCost(job.PaymentMethod), time.Now().Add(-workerStaleAfter), lng, lat, radiusMetres(job.SearchRadiusM),
		job.Skill, job.RecruiterID.Hex(), job.ID.Hex(), string(JobStatusDispatching), job.ID.Hex(), groupHex(job), preferredHex(job)).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	w := rows[0]
	return &NearbyCandidateResult{
		ID:             database.OID(w.ID),
		UserID:         database.OID(w.UserID),
		Name:           w.Name,
		ActiveSkill:    w.ActiveSkill,
		HourlyRate:     money.ToRupees(w.HourlyRatePaise),
		Rating:         w.Rating,
		TotalGigs:      w.TotalGigs,
		DistanceMeters: w.DistanceMeters,
		DistanceKm:     w.DistanceMeters / 1000.0,
	}, nil
}

// WorkerFitsJob says whether the worker offers the booking's service and was last seen inside its
// search radius
func (r *InstantWorkRepositoryImpl) WorkerFitsJob(ctx context.Context, job *InstantJob, workerID primitive.ObjectID) (bool, error) {
	lng, lat := pointArgs(job.Location)
	var n int64
	err := r.conn(ctx).Raw(`SELECT count(*) FROM instant_workers w
		WHERE w.user_id = ? AND lower(w.active_skill) = lower(?)
		  AND w.location IS NOT NULL AND ST_DWithin(w.location, `+point+`, ?)`,
		workerID.Hex(), job.Skill, lng, lat, radiusMetres(job.SearchRadiusM)).Scan(&n).Error
	return n > 0, err
}

// MakeOffer offers a locked booking to one worker until expiresAt
func (r *InstantWorkRepositoryImpl) MakeOffer(ctx context.Context, jobID, workerID primitive.ObjectID, expiresAt time.Time) (*InstantJob, error) {
	if err := r.conn(ctx).Exec(`INSERT INTO instant_job_offers (job_id, worker_id, expires_at) VALUES (?, ?, ?)`,
		jobID.Hex(), workerID.Hex(), expiresAt).Error; err != nil {
		return nil, err
	}
	return r.jobQuery(ctx, `UPDATE instant_jobs SET offered_to = ?, offer_expires_at = ?, offers_made = offers_made + 1
		WHERE id = ? RETURNING `+jobColumns, workerID.Hex(), expiresAt, jobID.Hex())
}

// CloseOffer records how a worker's offer ended: accepted, declined, expired or withdrawn
func (r *InstantWorkRepositoryImpl) CloseOffer(ctx context.Context, jobID, workerID primitive.ObjectID, outcome string) error {
	return r.conn(ctx).Exec(`UPDATE instant_job_offers SET outcome = ?, decided_at = now()
		WHERE job_id = ? AND worker_id = ? AND outcome = 'pending'`, outcome, jobID.Hex(), workerID.Hex()).Error
}

// ClearOffer takes the live offer off a locked booking (it ran out)
func (r *InstantWorkRepositoryImpl) ClearOffer(ctx context.Context, jobID primitive.ObjectID) error {
	return r.conn(ctx).Exec(`UPDATE instant_jobs SET offered_to = NULL, offer_expires_at = NULL WHERE id = ?`, jobID.Hex()).Error
}

// DeclineOffer is the worker turning down the booking they hold. It returns nil when they don't
// hold a live offer for it (it ran out, was taken or cancelled).
func (r *InstantWorkRepositoryImpl) DeclineOffer(ctx context.Context, jobID, workerID primitive.ObjectID) (*InstantJob, error) {
	job, err := r.jobQuery(ctx, `UPDATE instant_jobs SET offered_to = NULL, offer_expires_at = NULL
		WHERE id = ? AND status = ? AND offer_mode = ? AND offered_to = ? AND offer_expires_at > now()
		RETURNING `+jobColumns, jobID.Hex(), string(JobStatusDispatching), offerModeQueue, workerID.Hex())
	if err != nil || job == nil {
		return nil, err
	}
	return job, r.CloseOffer(ctx, jobID, workerID, "declined")
}

// OpenJob ends the one-at-a-time stage: any nearby free worker can now accept the booking
func (r *InstantWorkRepositoryImpl) OpenJob(ctx context.Context, jobID primitive.ObjectID) (*InstantJob, error) {
	return r.jobQuery(ctx, `UPDATE instant_jobs SET offer_mode = ?, offered_to = NULL, offer_expires_at = NULL
		WHERE id = ? RETURNING `+jobColumns, offerModeOpen, jobID.Hex())
}

// LiveOfferForWorker is the booking offered to this worker right now, if any
func (r *InstantWorkRepositoryImpl) LiveOfferForWorker(ctx context.Context, workerID primitive.ObjectID) (*InstantJob, error) {
	return r.jobQuery(ctx, `SELECT `+jobColumns+` FROM instant_jobs
		WHERE offered_to = ? AND status = ? AND offer_mode = ? AND offer_expires_at > now() AND expires_at > now()
		ORDER BY offer_expires_at LIMIT 1`, workerID.Hex(), string(JobStatusDispatching), offerModeQueue)
}

// DeclinedWorkers are the workers who turned this booking down or cancelled it, so the alert to
// everyone nearby leaves them out
func (r *InstantWorkRepositoryImpl) DeclinedWorkers(ctx context.Context, jobID primitive.ObjectID) (map[primitive.ObjectID]bool, error) {
	var ids []string
	if err := r.conn(ctx).Raw(`SELECT worker_id FROM instant_job_offers WHERE job_id = ? AND outcome IN ('declined', 'worker_cancelled')`,
		jobID.Hex()).Scan(&ids).Error; err != nil {
		return nil, err
	}
	out := make(map[primitive.ObjectID]bool, len(ids))
	for _, id := range ids {
		out[database.OID(id)] = true
	}
	return out, nil
}
