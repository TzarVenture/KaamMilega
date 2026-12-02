package instant_work

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"time"

	"km-backend/internal/common/money"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// InstantService is one bookable service on the rate card (set by KaamMilega, not the hirer)
type InstantService struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	HourlyRate  float64 `json:"hourly_rate"` // rupees an hour
	RatePaise   int64   `json:"-"`
	Active      bool    `json:"active"`
}

// JobCodes are the codes the hirer reads out to the worker: one to start, one to finish
type JobCodes struct {
	StartCode string `json:"start_code,omitempty"`
	EndCode   string `json:"end_code,omitempty"`
}

// newGigCode is a random 4-digit code
func newGigCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		panic(err) // the system's random source failing is not recoverable
	}
	return fmt.Sprintf("%04d", n.Int64())
}

type serviceRow struct {
	Code            string
	Name            string
	Description     string
	HourlyRatePaise int64
	Active          bool
}

func (r serviceRow) toDomain() InstantService {
	return InstantService{Code: r.Code, Name: r.Name, Description: r.Description,
		HourlyRate: money.ToRupees(r.HourlyRatePaise), RatePaise: r.HourlyRatePaise, Active: r.Active}
}

func (r *InstantWorkRepositoryImpl) ListServices(ctx context.Context, activeOnly bool) ([]InstantService, error) {
	q := `SELECT code, name, description, hourly_rate_paise, active FROM instant_services`
	if activeOnly {
		q += ` WHERE active`
	}
	var rows []serviceRow
	if err := r.conn(ctx).Raw(q + ` ORDER BY sort_order, name`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]InstantService, len(rows))
	for i, row := range rows {
		out[i] = row.toDomain()
	}
	return out, nil
}

func (r *InstantWorkRepositoryImpl) GetService(ctx context.Context, code string) (*InstantService, error) {
	var rows []serviceRow
	if err := r.conn(ctx).Raw(`SELECT code, name, description, hourly_rate_paise, active FROM instant_services WHERE code = ?`,
		code).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	s := rows[0].toDomain()
	return &s, nil
}

// StartJob starts an accepted job when the start code matches, and sets the code to finish it.
// It returns nil when the job isn't in that state or the code is wrong.
func (r *InstantWorkRepositoryImpl) StartJob(ctx context.Context, jobID, candidateID primitive.ObjectID, startCode, endCode string) (*InstantJob, error) {
	return r.jobQuery(ctx, `UPDATE instant_jobs SET status = ?, started_at = now(), end_code = ?
		WHERE id = ? AND candidate_id = ? AND status = ? AND start_code = ? RETURNING `+jobColumns,
		string(JobStatusInProgress), endCode, jobID.Hex(), candidateID.Hex(), string(JobStatusAccepted), startCode)
}

// EndJob finishes a started job with its billed time and amount. Only one end can win.
func (r *InstantWorkRepositoryImpl) EndJob(ctx context.Context, jobID primitive.ObjectID, endedAt time.Time, billedMinutes int, amountPaise int64) (*InstantJob, error) {
	return r.moveJob(ctx, `status = ?, ended_at = ?, completed_at = ?, billed_minutes = ?, amount_paise = ?`,
		`id = ? AND status = ?`, ErrJobWrongState,
		string(JobStatusCompleted), endedAt, endedAt, billedMinutes, amountPaise, jobID.Hex(), string(JobStatusInProgress))
}

// MarkJobPaid closes a finished job as paid. Only one payment can win.
func (r *InstantWorkRepositoryImpl) MarkJobPaid(ctx context.Context, jobID primitive.ObjectID) (*InstantJob, error) {
	return r.moveJob(ctx, `status = ?, paid_at = now(), closed_at = now()`,
		`id = ? AND status = ? AND paid_at IS NULL`, ErrJobWrongState,
		string(JobStatusClosed), jobID.Hex(), string(JobStatusCompleted))
}

// RateJob saves the hirer's rating of the worker, once, after the job is finished
func (r *InstantWorkRepositoryImpl) RateJob(ctx context.Context, jobID, recruiterID primitive.ObjectID, rating int, comment string) (*InstantJob, error) {
	return r.moveJob(ctx, `rating = ?, rating_comment = ?, rated_at = now()`,
		`id = ? AND recruiter_id = ? AND candidate_id IS NOT NULL AND rated_at IS NULL AND status IN ?`, ErrAlreadyRated,
		rating, comment, jobID.Hex(), recruiterID.Hex(), statusList([]JobStatus{JobStatusCompleted, JobStatusClosed}))
}

// RefreshWorkerRating sets the worker's rating to the average of their rated gigs
func (r *InstantWorkRepositoryImpl) RefreshWorkerRating(ctx context.Context, userID primitive.ObjectID) error {
	return r.conn(ctx).Exec(`UPDATE instant_workers SET rating = COALESCE((
			SELECT round(avg(rating)::numeric, 2) FROM instant_jobs WHERE candidate_id = ? AND rating IS NOT NULL), 0)
		WHERE user_id = ?`, userID.Hex(), userID.Hex()).Error
}
