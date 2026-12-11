package instant_work

import (
	"context"
	"fmt"
	"log"
	"time"

	"km-backend/internal/common/money"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// A kaam left running (both sides forgot to end it) must not bill on while nobody is there.
// kaamRemindAfter after the start (or the hours booked plus an hour, if longer) both sides get a
// push that it is still running. kaamAutoEndAfter after that reminder the server ends it, billed
// only up to the reminder time; the hirer is told they can contact support if the bill is wrong.
const (
	kaamRemindAfter  = 4 * time.Hour
	kaamAutoEndAfter = time.Hour
)

// remindLongKaam tells both sides of each kaam running past its time that it is still running
func (s *InstantWorkServiceImpl) remindLongKaam(ctx context.Context) error {
	jobs, err := s.repo.MarkLongKaamReminded(ctx, kaamRemindAfter, offerSweepBatch)
	if err != nil {
		return err
	}
	for i := range jobs {
		job := &jobs[i]
		label := s.skillLabel(ctx, job.Skill)
		meta := map[string]interface{}{"job_id": job.ID.Hex()}
		s.notify(notification.CreateNotificationRequest{
			UserID: job.RecruiterID, Type: "instant_job_still_running", Category: notification.CategoryJobs,
			Title:   "Is the kaam finished?",
			Message: fmt.Sprintf("Your %s booking is still running and being billed. Finish it in the app if the work is done.", label),
			Link:    "/instant-milega?mode=hire", Metadata: meta,
		})
		if job.CandidateID != nil {
			s.notify(notification.CreateNotificationRequest{
				UserID: *job.CandidateID, Type: "instant_job_still_running", Category: notification.CategoryJobs,
				Title:   "Is the kaam finished?",
				Message: fmt.Sprintf("Your %s kaam is still running. Enter the end code if the work is done, or it ends on its own in an hour.", label),
				Link:    "/instant-milega", Metadata: meta,
			})
		}
	}
	return nil
}

// autoEndKaam ends each kaam still running kaamAutoEndAfter after its reminder, billed up to the
// reminder, and tells the hirer
func (s *InstantWorkServiceImpl) autoEndKaam(ctx context.Context) error {
	due, err := s.repo.KaamToAutoEnd(ctx, kaamAutoEndAfter, offerSweepBatch)
	if err != nil {
		return err
	}
	for _, d := range due {
		id := d.ID
		job, err := s.repo.GetJobByID(ctx, id)
		if err != nil || job == nil || job.Status != JobStatusInProgress {
			continue
		}
		ended, err := s.endGigAt(ctx, job, d.RemindedAt)
		if err != nil {
			log.Printf("instant work: auto-ending %s: %v", id.Hex(), err) // the worker ended it meanwhile, most likely
			continue
		}
		if err := s.repo.MarkAutoEnded(ctx, id); err != nil {
			log.Printf("instant work: marking %s auto-ended: %v", id.Hex(), err)
		}
		s.notify(notification.CreateNotificationRequest{
			UserID: ended.RecruiterID, Type: "instant_job_auto_ended", Category: notification.CategoryJobs,
			Title: "We ended your booking",
			Message: fmt.Sprintf("Your %s booking was still running, so we ended it. You're billed %s, up to the time we reminded you. If this is wrong, contact support from Help.",
				s.skillLabel(ctx, ended.Skill), money.INR(ended.AmountPaise)),
			Link: "/instant-milega?mode=hire", Metadata: map[string]interface{}{"job_id": id.Hex()},
		})
	}
	return nil
}

// ---------------------------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------------------------

// MarkLongKaamReminded sets reminded_at on running kaam past their time (remindAfter, or the hours
// booked plus an hour if longer) that weren't reminded yet, and returns them
func (r *InstantWorkRepositoryImpl) MarkLongKaamReminded(ctx context.Context, remindAfter time.Duration, limit int) ([]InstantJob, error) {
	return r.jobsQuery(ctx, `UPDATE instant_jobs SET reminded_at = now(), updated_at = now()
		WHERE id IN (SELECT id FROM instant_jobs WHERE status = ? AND reminded_at IS NULL
			AND started_at <= now() - greatest(?::interval, make_interval(hours => coalesce(duration_hours, 0) + 1))
			ORDER BY started_at LIMIT ? FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColumns, string(JobStatusInProgress), interval(remindAfter), limit)
}

// kaamDue is a running kaam to end, and when both sides were reminded
type kaamDue struct {
	ID         primitive.ObjectID
	RemindedAt time.Time
}

// KaamToAutoEnd lists running kaam reminded at least endAfter ago
func (r *InstantWorkRepositoryImpl) KaamToAutoEnd(ctx context.Context, endAfter time.Duration, limit int) ([]kaamDue, error) {
	var rows []struct {
		ID         string
		RemindedAt time.Time
	}
	err := r.conn(ctx).Raw(`SELECT id, reminded_at FROM instant_jobs WHERE status = ? AND reminded_at <= now() - ?::interval
		ORDER BY reminded_at LIMIT ?`, string(JobStatusInProgress), interval(endAfter), limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]kaamDue, 0, len(rows))
	for _, row := range rows {
		out = append(out, kaamDue{ID: database.OID(row.ID), RemindedAt: row.RemindedAt})
	}
	return out, nil
}

// MarkAutoEnded records that the server ended this kaam
func (r *InstantWorkRepositoryImpl) MarkAutoEnded(ctx context.Context, jobID primitive.ObjectID) error {
	return r.conn(ctx).Exec(`UPDATE instant_jobs SET auto_ended = true WHERE id = ?`, jobID.Hex()).Error
}
