package instant_work

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Worker ratings (G6): the worker's own reviews from hirers, with the average and count the
// hirer sees on the worker card, newest rating first, a page at a time.

// StarCounts is how many ratings of each star the worker has
type StarCounts struct {
	Five  int `json:"5"`
	Four  int `json:"4"`
	Three int `json:"3"`
	Two   int `json:"2"`
	One   int `json:"1"`
}

// RatingItem is one review. It names the hirer by first name only and never carries an address,
// phone number or code.
type RatingItem struct {
	JobID       primitive.ObjectID `json:"job_id"`
	Rating      int                `json:"rating"`
	Comment     string             `json:"comment,omitempty"`
	HirerName   string             `json:"hirer_name,omitempty"`
	Skill       string             `json:"skill"`
	ServiceName string             `json:"service_name"`
	RatedAt     time.Time          `json:"rated_at"`
}

// RatingsPage is the summary (on every page) and one page of reviews. NextBefore is set when older
// reviews exist: pass it as ?before= for the next page.
type RatingsPage struct {
	Average    float64      `json:"average"` // 0 before the first rating; same rounding as the worker card
	Count      int          `json:"count"`
	Stars      StarCounts   `json:"stars"`
	Items      []RatingItem `json:"items"`
	NextBefore string       `json:"next_before,omitempty"`
}

// RatingSummary is the worker's average, count and star counts
type RatingSummary struct {
	Average float64
	Count   int
	Stars   StarCounts
}

// CandidateRatings lists the worker's reviews, newest rating first
func (s *InstantWorkServiceImpl) CandidateRatings(ctx context.Context, candidateID primitive.ObjectID, before *primitive.ObjectID, limit int) (*RatingsPage, error) {
	limit = historyLimit(limit)
	sum, err := s.repo.WorkerRatingSummary(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	// One extra row tells whether an older page exists
	jobs, err := s.repo.ListWorkerRatings(ctx, candidateID, before, limit+1)
	if err != nil {
		return nil, err
	}
	page := &RatingsPage{Average: sum.Average, Count: sum.Count, Stars: sum.Stars, Items: make([]RatingItem, 0, len(jobs))}
	if len(jobs) > limit {
		jobs = jobs[:limit]
		page.NextBefore = jobs[limit-1].ID.Hex()
	}
	names := s.serviceNames(ctx, len(jobs) > 0)
	for _, j := range jobs {
		item := RatingItem{
			JobID: j.ID, Rating: j.Rating, Comment: j.RatingComment, HirerName: firstName(j.RecruiterName),
			Skill: j.Skill, ServiceName: j.Skill,
		}
		if j.RatedAt != nil {
			item.RatedAt = *j.RatedAt
		}
		if name, ok := names[j.Skill]; ok {
			item.ServiceName = name
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// serviceNames maps service codes to their names from the rate card; a lookup failure (or need
// false) only costs the names
func (s *InstantWorkServiceImpl) serviceNames(ctx context.Context, need bool) map[string]string {
	names := map[string]string{}
	if !need {
		return names
	}
	if services, err := s.repo.ListServices(ctx, false); err == nil {
		for _, svc := range services {
			names[svc.Code] = svc.Name
		}
	}
	return names
}

// WorkerRatingSummary counts the worker's ratings. The average is rounded like instant_workers.rating
// (RefreshWorkerRating), so this screen and the hirer's worker card agree.
func (r *InstantWorkRepositoryImpl) WorkerRatingSummary(ctx context.Context, userID primitive.ObjectID) (*RatingSummary, error) {
	var row struct {
		Average                            float64
		Count, Five, Four, Three, Two, One int
	}
	err := r.conn(ctx).Raw(`SELECT coalesce(round(avg(rating)::numeric, 2), 0)::float8 AS average, count(*) AS count,
			count(*) FILTER (WHERE rating = 5) AS five, count(*) FILTER (WHERE rating = 4) AS four,
			count(*) FILTER (WHERE rating = 3) AS three, count(*) FILTER (WHERE rating = 2) AS two,
			count(*) FILTER (WHERE rating = 1) AS one
		FROM instant_jobs WHERE candidate_id = ? AND rating IS NOT NULL`, userID.Hex()).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	return &RatingSummary{Average: row.Average, Count: row.Count,
		Stars: StarCounts{Five: row.Five, Four: row.Four, Three: row.Three, Two: row.Two, One: row.One}}, nil
}

// ListWorkerRatings returns up to limit of the worker's rated jobs, newest rating first, older than
// the job before (when given). An unknown or unrated before id gives an empty list.
func (r *InstantWorkRepositoryImpl) ListWorkerRatings(ctx context.Context, userID primitive.ObjectID, before *primitive.ObjectID, limit int) ([]InstantJob, error) {
	q := `SELECT ` + jobColumns + ` FROM instant_jobs WHERE candidate_id = ? AND rating IS NOT NULL`
	args := []interface{}{userID.Hex()}
	if before != nil {
		q += ` AND (rated_at, id) < (SELECT rated_at, id FROM instant_jobs WHERE id = ?)`
		args = append(args, before.Hex())
	}
	q += ` ORDER BY rated_at DESC, id DESC LIMIT ?`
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
