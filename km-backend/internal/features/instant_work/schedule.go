package instant_work

import (
	"context"
	"fmt"
	"log"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Bookings for later (G8). A scheduled booking waits as SCHEDULED, asking nobody. scheduleLead
// before its time the background worker turns it into a normal booking: the usual one-at-a-time
// search (same worker first on Book again), running until the chosen time. Nobody by then: it
// ends as EXPIRED and the hirer gets a push. The hirer may book now as usual meanwhile.
const (
	scheduleLead     = 30 * time.Minute
	scheduleMinAhead = time.Hour
	scheduleMaxAhead = 72 * time.Hour
	scheduleFirst    = 8  // first start time 8:00 am
	scheduleLast     = 20 // last start time 8:00 pm
	maxScheduled     = 3
)

// indiaTime is IST, the clock the start times are on
var indiaTime = time.FixedZone("IST", 5*3600+30*60)

var (
	ErrScheduleInvalid  = apperr.New("INSTANT_SCHEDULE_INVALID", "pick a start time every 30 minutes from 8 am to 8 pm, at least 1 hour and at most 3 days from now")
	ErrTooManyScheduled = apperr.New("INSTANT_TOO_MANY_SCHEDULED", "you already have 3 bookings for later. Cancel one to add another")
)

// checkScheduleTime says whether at is a start time a hirer may pick now
func checkScheduleTime(at, now time.Time) error {
	local := at.In(indiaTime)
	minutes := local.Hour()*60 + local.Minute()
	switch {
	case local.Second() != 0 || local.Nanosecond() != 0 || local.Minute()%30 != 0,
		minutes < scheduleFirst*60 || minutes > scheduleLast*60,
		at.Before(now.Add(scheduleMinAhead)), at.After(now.Add(scheduleMaxAhead)):
		return ErrScheduleInvalid
	}
	return nil
}

// ScheduledBookings lists the hirer's bookings for later that haven't started their search,
// soonest first
func (s *InstantWorkServiceImpl) ScheduledBookings(ctx context.Context, recruiterID primitive.ObjectID) ([]InstantJob, error) {
	jobs, err := s.repo.ListScheduledJobs(ctx, recruiterID)
	if err != nil {
		return nil, err
	}
	// A booking for several workers shows once, its first place carrying the whole group
	out := jobs[:0]
	seen := map[primitive.ObjectID]bool{}
	for _, j := range jobs {
		if j.GroupID != nil {
			if seen[*j.GroupID] {
				continue
			}
			seen[*j.GroupID] = true
			s.withGroup(ctx, &j)
		}
		out = append(out, j)
	}
	return out, nil
}

// startScheduled turns the bookings whose search is due into normal bookings and makes the first
// offer. Their search ends like any other booking's, in expireSearches.
func (s *InstantWorkServiceImpl) startScheduled(ctx context.Context) error {
	started, err := s.repo.StartDueScheduledJobs(ctx, scheduleLead, offerSweepBatch)
	if err != nil {
		return err
	}
	told := map[primitive.ObjectID]bool{} // a booking for several workers gets one push
	for i := range started {
		job := &started[i]
		if err := s.offerNext(ctx, job.ID); err != nil {
			log.Printf("instant work: first offer for scheduled %s: %v", job.ID.Hex(), err)
		}
		if job.GroupID != nil {
			if told[*job.GroupID] {
				continue
			}
			told[*job.GroupID] = true
			s.notifyScheduled(ctx, job, "instant_job_search_started", "Finding your workers",
				"We're finding workers for your %s booking at %s.")
			continue
		}
		s.notifyScheduled(ctx, job, "instant_job_search_started", "Finding your worker",
			"We're finding a worker for your %s booking at %s.")
	}
	return nil
}

// expireSearches ends the bookings that reached the end of their search with nobody, booked now or
// for later, and tells each hirer. The hirer's app also expires its own bookings when it loads
// (ExpireStaleJobs); a booking it got to first gets no push, as the hirer is looking at it.
func (s *InstantWorkServiceImpl) expireSearches(ctx context.Context) error {
	expired, err := s.repo.ExpireUnacceptedJobs(ctx, offerSweepBatch)
	if err != nil {
		return err
	}
	groups := map[primitive.ObjectID]bool{}
	defer func() { s.endGroupSearches(ctx, groups) }() // one push per booking for several workers
	for i := range expired {
		job := &expired[i]
		if job.GroupID != nil {
			groups[*job.GroupID] = true
			continue
		}
		if job.ScheduledAt != nil {
			s.notifyScheduled(ctx, job, "instant_job_expired", "No worker found",
				"Nobody was free for your %s booking at %s. Book again to try now.")
			continue
		}
		s.notify(notification.CreateNotificationRequest{
			UserID:   job.RecruiterID,
			Type:     "instant_job_expired",
			Category: notification.CategoryJobs,
			Title:    "No worker found",
			Message:  fmt.Sprintf("Nobody was free for your %s booking. Book again to try now.", s.skillLabel(ctx, job.Skill)),
			Link:     "/instant-milega?mode=hire",
			Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
		})
	}
	return nil
}

// notifyScheduled tells the hirer about their booking for later; format takes the service and the
// start time
func (s *InstantWorkServiceImpl) notifyScheduled(ctx context.Context, job *InstantJob, kind, title, format string) {
	when := ""
	if job.ScheduledAt != nil {
		when = job.ScheduledAt.In(indiaTime).Format("3:04 pm")
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   job.RecruiterID,
		Type:     kind,
		Category: notification.CategoryJobs,
		Title:    title,
		Message:  fmt.Sprintf(format, s.skillLabel(ctx, job.Skill), when),
		Link:     "/instant-milega?mode=hire",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
	})
}

// ---------------------------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------------------------

func (r *InstantWorkRepositoryImpl) jobsQuery(ctx context.Context, sql string, args ...interface{}) ([]InstantJob, error) {
	var rows []jobRow
	if err := r.conn(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	jobs := make([]InstantJob, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, *row.toDomain())
	}
	return jobs, nil
}

// CountScheduledJobs is how many bookings for later the hirer has waiting; a booking for several
// workers counts once
func (r *InstantWorkRepositoryImpl) CountScheduledJobs(ctx context.Context, recruiterID primitive.ObjectID) (int, error) {
	var n int
	err := r.conn(ctx).Raw(`SELECT count(DISTINCT coalesce(group_id, id)) FROM instant_jobs WHERE recruiter_id = ? AND status = ?`,
		recruiterID.Hex(), string(JobStatusScheduled)).Scan(&n).Error
	return n, err
}

// ListScheduledJobs is the hirer's waiting bookings for later, soonest first
func (r *InstantWorkRepositoryImpl) ListScheduledJobs(ctx context.Context, recruiterID primitive.ObjectID) ([]InstantJob, error) {
	return r.jobsQuery(ctx, `SELECT `+jobColumns+` FROM instant_jobs WHERE recruiter_id = ? AND status = ?
		ORDER BY scheduled_at, id`, recruiterID.Hex(), string(JobStatusScheduled))
}

// StartDueScheduledJobs moves bookings whose time is within lead into the search, which runs until
// their time (a few minutes at least, when the background worker ran late). Rows another server is
// moving are skipped.
func (r *InstantWorkRepositoryImpl) StartDueScheduledJobs(ctx context.Context, lead time.Duration, limit int) ([]InstantJob, error) {
	return r.jobsQuery(ctx, `UPDATE instant_jobs SET status = ?, offer_mode = ?, offered_to = NULL, offer_expires_at = NULL,
			expires_at = greatest(scheduled_at, now() + ?::interval), updated_at = now()
		WHERE id IN (SELECT id FROM instant_jobs WHERE status = ? AND scheduled_at <= now() + ?::interval
			ORDER BY scheduled_at LIMIT ? FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColumns,
		string(JobStatusDispatching), offerModeQueue, interval(bookingWindow),
		string(JobStatusScheduled), interval(lead), limit)
}

// ExpireUnacceptedJobs ends the searches that reached their end with nobody (bookings now and for
// later), and closes any offer still out. Rows another server is moving are skipped.
func (r *InstantWorkRepositoryImpl) ExpireUnacceptedJobs(ctx context.Context, limit int) ([]InstantJob, error) {
	jobs, err := r.jobsQuery(ctx, `UPDATE instant_jobs SET status = ?, offered_to = NULL, offer_expires_at = NULL, updated_at = now()
		WHERE id IN (SELECT id FROM instant_jobs WHERE status = ? AND expires_at <= now()
			ORDER BY expires_at LIMIT ? FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColumns, string(JobStatusExpired), string(JobStatusDispatching), limit)
	if err != nil || len(jobs) == 0 {
		return jobs, err
	}
	ids := make([]string, len(jobs))
	for i, j := range jobs {
		ids[i] = j.ID.Hex()
	}
	return jobs, r.conn(ctx).Exec(`UPDATE instant_job_offers SET outcome = 'expired', decided_at = now()
		WHERE job_id IN ? AND outcome = 'pending'`, ids).Error
}

// interval is d as a Postgres interval
func interval(d time.Duration) string { return fmt.Sprintf("%d seconds", int(d.Seconds())) }
