package instant_work

import (
	"context"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Booking history: the hirer's past bookings and the worker's past kaam, newest first, a page at a
// time. Only ended bookings are listed; the one going on now comes from the active-job endpoints.

const (
	historyDefaultLimit = 20
	historyMaxLimit     = 50
)

// historySide says whose history is listed. It picks a fixed column, so no caller text reaches
// the SQL.
type historySide int

const (
	historyHirer historySide = iota
	historyWorker
)

// Hirer: finished (paid or payment due), cancelled and expired bookings
var hirerHistoryStatuses = []JobStatus{JobStatusCompleted, JobStatusClosed, JobStatusCancelled, JobStatusExpired}

// Worker: kaam they finished (paid, or waiting for the hirer's payment), and bookings the hirer
// cancelled after they accepted (history filters on candidate_id, so no other cancel shows)
var workerHistoryStatuses = []JobStatus{JobStatusCompleted, JobStatusClosed, JobStatusCancelled}

// HistoryItem is one past booking. It never carries phone numbers or the start and end codes.
type HistoryItem struct {
	ID            primitive.ObjectID `json:"id"`
	Status        JobStatus          `json:"status"` // CLOSED paid, COMPLETED payment due, CANCELLED, EXPIRED (nobody accepted)
	Skill         string             `json:"skill"`
	ServiceName   string             `json:"service_name"`
	Address       string             `json:"address,omitempty"`     // hirer only
	WorkerName    string             `json:"worker_name,omitempty"` // hirer only: the worker's first name
	HirerName     string             `json:"hirer_name,omitempty"`  // worker only: the hirer's first name
	PayRate       float64            `json:"pay_rate"`              // rupees per hour
	DurationHours int                `json:"duration_hours"`        // hours booked (an estimate; billing follows the time worked)
	CreatedAt     time.Time          `json:"created_at"`
	StartedAt     *time.Time         `json:"started_at,omitempty"`
	EndedAt       *time.Time         `json:"ended_at,omitempty"`
	BilledMinutes int                `json:"billed_minutes,omitempty"`
	Amount        float64            `json:"amount,omitempty"` // rupees billed (or the cancellation fee); the worker gets all of it
	PaidAt        *time.Time         `json:"paid_at,omitempty"`
	Rating        int                `json:"rating,omitempty"` // stars the hirer gave
	RatingComment string             `json:"rating_comment,omitempty"`
}

// HistoryPage is one page of history. NextBefore is set when there are older bookings: pass it as
// ?before= to get the next page.
type HistoryPage struct {
	Items      []HistoryItem `json:"items"`
	NextBefore string        `json:"next_before,omitempty"`
}

// historyLimit keeps the page size between 1 and historyMaxLimit
func historyLimit(n int) int {
	if n <= 0 {
		return historyDefaultLimit
	}
	if n > historyMaxLimit {
		return historyMaxLimit
	}
	return n
}

// firstName is the first word of a name, so history never shows anyone's full name
func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

func toHistoryItem(j *InstantJob, side historySide, names map[string]string) HistoryItem {
	item := HistoryItem{
		ID:            j.ID,
		Status:        j.Status,
		Skill:         j.Skill,
		ServiceName:   j.Skill,
		PayRate:       j.PayRate,
		DurationHours: j.DurationHours,
		CreatedAt:     j.CreatedAt,
		StartedAt:     j.StartedAt,
		EndedAt:       j.EndedAt,
		BilledMinutes: j.BilledMinutes,
		Amount:        j.Amount,
		PaidAt:        j.PaidAt,
		Rating:        j.Rating,
		RatingComment: j.RatingComment,
	}
	if name, ok := names[j.Skill]; ok {
		item.ServiceName = name
	}
	if side == historyHirer {
		item.Address = j.Address
		item.WorkerName = firstName(j.CandidateName)
	} else {
		item.HirerName = firstName(j.RecruiterName)
	}
	return item
}

// RecruiterHistory lists the hirer's past bookings, newest first
func (s *InstantWorkServiceImpl) RecruiterHistory(ctx context.Context, recruiterID primitive.ObjectID, before *primitive.ObjectID, limit int) (*HistoryPage, error) {
	// Bookings nobody accepted in time are marked expired first, so they show up here
	if err := s.repo.ExpireStaleJobs(ctx, recruiterID); err != nil {
		return nil, err
	}
	return s.history(ctx, historyHirer, recruiterID, before, limit)
}

// CandidateHistory lists the worker's past kaam, newest first
func (s *InstantWorkServiceImpl) CandidateHistory(ctx context.Context, candidateID primitive.ObjectID, before *primitive.ObjectID, limit int) (*HistoryPage, error) {
	return s.history(ctx, historyWorker, candidateID, before, limit)
}

func (s *InstantWorkServiceImpl) history(ctx context.Context, side historySide, userID primitive.ObjectID, before *primitive.ObjectID, limit int) (*HistoryPage, error) {
	limit = historyLimit(limit)
	// One extra row tells whether an older page exists
	jobs, err := s.repo.ListJobHistory(ctx, side, userID, before, limit+1)
	if err != nil {
		return nil, err
	}
	page := &HistoryPage{Items: make([]HistoryItem, 0, len(jobs))}
	if len(jobs) > limit {
		jobs = jobs[:limit]
		page.NextBefore = jobs[limit-1].ID.Hex()
	}
	names := map[string]string{}
	if len(jobs) > 0 {
		// Service names from the rate card, all at once; a lookup failure only costs the names
		if services, err := s.repo.ListServices(ctx, false); err == nil {
			for _, svc := range services {
				names[svc.Code] = svc.Name
			}
		}
	}
	for i := range jobs {
		page.Items = append(page.Items, toHistoryItem(&jobs[i], side, names))
	}
	return page, nil
}

// ListJobHistory returns up to limit of the user's ended jobs, newest first, older than the job
// before (when given). An unknown before id gives an empty list.
func (r *InstantWorkRepositoryImpl) ListJobHistory(ctx context.Context, side historySide, userID primitive.ObjectID, before *primitive.ObjectID, limit int) ([]InstantJob, error) {
	column, statuses := "recruiter_id", hirerHistoryStatuses
	if side == historyWorker {
		column, statuses = "candidate_id", workerHistoryStatuses
	}
	q := `SELECT ` + jobColumns + ` FROM instant_jobs WHERE ` + column + ` = ? AND status IN ?`
	args := []interface{}{userID.Hex(), statusList(statuses)}
	if before != nil {
		q += ` AND (created_at, id) < (SELECT created_at, id FROM instant_jobs WHERE id = ?)`
		args = append(args, before.Hex())
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	var rows []jobRow
	if err := r.conn(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	jobs := make([]InstantJob, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, *row.toDomain())
	}
	return jobs, nil
}
