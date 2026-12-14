package instant_work

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Bookings for 2 to 5 workers doing the same task (G10). The booking is a group; each worker gets a
// normal booking row of their own in it (offers, codes, pay, cancel fee, auto-end, rating, receipt,
// SOS and report all work per row, unchanged). A one-worker booking has no group, exactly as before.
//
// The hirer books once (/dispatch with workers: N), and every row searches at the same time until
// the usual booking window ends. Workers found by then go ahead; the rest expire, and the hirer gets
// one push for the whole booking ("2 of 3 workers found"). One worker never holds two rows of the
// same booking: the offer queue skips them, the open list hides it, and the claim refuses it.

const maxGroupWorkers = 5

// What the hirer's group view says about the booking as a whole
const (
	GroupScheduled = "scheduled" // a booking for later that hasn't started its search
	GroupSearching = "searching" // still finding workers for some of the places
	GroupFilled    = "filled"    // every worker found
	GroupPartial   = "partial"   // the search ended with some workers found
	GroupNone      = "none"      // the search ended with nobody
	GroupCancelled = "cancelled" // the hirer called off the whole booking
)

var (
	ErrWorkersInvalid = apperr.New("INSTANT_WORKERS_INVALID", fmt.Sprintf("a booking can have 1 to %d workers", maxGroupWorkers))
	ErrGroupNotFound  = apperr.New("INSTANT_GROUP_NOT_FOUND", "booking not found")
)

// BookingGroup is the hirer's view of a booking for several workers: how many they asked for, how
// many are found, and each worker's own booking (with its codes, ETA and worker card)
type BookingGroup struct {
	ID             primitive.ObjectID `json:"id"`
	RecruiterID    primitive.ObjectID `json:"-"`
	WorkersWanted  int                `json:"workers_wanted"`
	WorkersFound   int                `json:"workers_found"`   // accepted and not cancelled since
	StillSearching int                `json:"still_searching"` // places still being offered (or waiting, when for later)
	Status         string             `json:"status"`          // scheduled, searching, filled, partial, none or cancelled
	CreatedAt      time.Time          `json:"created_at"`
	Jobs           []InstantJob       `json:"jobs"`

	stored string // the row's own status: searching, ended (its end push went out) or cancelled
}

// groupWorkers is how many workers the request asks for: 1 when left out (old apps)
func groupWorkers(req CreateInstantJobRequest) (int, error) {
	switch {
	case req.Workers == 0:
		return 1, nil
	case req.Workers < 1 || req.Workers > maxGroupWorkers:
		return 0, ErrWorkersInvalid
	}
	return req.Workers, nil
}

// summarise fills in the counts and the status from the group's rows
func (g *BookingGroup) summarise() {
	g.WorkersFound, g.StillSearching = 0, 0
	scheduled := 0
	for _, j := range g.Jobs {
		switch {
		case j.Status == JobStatusScheduled:
			scheduled++
			g.StillSearching++
		case j.Status == JobStatusDispatching:
			g.StillSearching++
		case j.CandidateID != nil && j.Status != JobStatusCancelled && j.Status != JobStatusExpired:
			g.WorkersFound++
		}
	}
	switch {
	case g.stored == "cancelled":
		g.Status = GroupCancelled
	case scheduled > 0:
		g.Status = GroupScheduled
	case g.StillSearching > 0:
		g.Status = GroupSearching
	case g.WorkersFound >= g.WorkersWanted:
		g.Status = GroupFilled
	case g.WorkersFound > 0:
		g.Status = GroupPartial
	default:
		g.Status = GroupNone
	}
}

// GetGroup is the hirer's view of their booking for several workers; anyone else gets
// ErrGroupNotFound, the same as for an id that doesn't exist
func (s *InstantWorkServiceImpl) GetGroup(ctx context.Context, recruiterID, groupID primitive.ObjectID) (*BookingGroup, error) {
	g, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if g == nil || g.RecruiterID != recruiterID {
		return nil, ErrGroupNotFound
	}
	// Places nobody took in time are marked expired now, as the hirer's other reads do
	if err := s.expireStale(ctx, recruiterID); err != nil {
		return nil, err
	}
	return s.fillGroup(ctx, g)
}

// fillGroup loads the group's bookings with the hirer's extras on each
func (s *InstantWorkServiceImpl) fillGroup(ctx context.Context, g *BookingGroup) (*BookingGroup, error) {
	jobs, err := s.repo.GroupJobs(ctx, g.ID)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		j := &jobs[i]
		if j.Status != JobStatusAccepted && j.Status != JobStatusInProgress {
			j.RecruiterMobile, j.CandidateMobile = "", ""
		}
		s.addHirerExtras(ctx, j)
	}
	g.Jobs = jobs
	g.summarise()
	return g, nil
}

// withGroup adds the whole booking to one of its parts, for the hirer
func (s *InstantWorkServiceImpl) withGroup(ctx context.Context, job *InstantJob) {
	if job == nil || job.GroupID == nil {
		return
	}
	g, err := s.repo.GetGroup(ctx, *job.GroupID)
	if err == nil && g != nil {
		g, err = s.fillGroup(ctx, g)
	}
	if err != nil {
		log.Printf("instant work: group %s: %v", job.GroupID.Hex(), err)
		return
	}
	job.Group = g
}

// CancelGroup calls off the whole booking: each worker's part goes through the usual cancel rules
// (free while still searching, the fee once accepted). Parts already started or finished carry on.
func (s *InstantWorkServiceImpl) CancelGroup(ctx context.Context, recruiterID, groupID primitive.ObjectID) (*BookingGroup, error) {
	g, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if g == nil || g.RecruiterID != recruiterID {
		return nil, ErrGroupNotFound
	}
	jobs, err := s.repo.GroupJobs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	// Every part is tried. One that moved on meanwhile (ErrJobWrongState) is tried once more from
	// its new state: a worker who accepted it just now is called off with the usual rules, and one
	// that started carries on.
	var failed error
	for _, j := range jobs {
		switch j.Status {
		case JobStatusDispatching, JobStatusScheduled, JobStatusAccepted:
			_, err := s.CancelSpotJob(ctx, recruiterID, j.ID)
			if errors.Is(err, ErrJobWrongState) {
				_, err = s.CancelSpotJob(ctx, recruiterID, j.ID)
			}
			if err != nil && !errors.Is(err, ErrJobWrongState) && failed == nil {
				failed = err
			}
		}
	}
	// Marked cancelled only when every part that could be called off was, so the hirer never sees
	// "cancelled" while a place is still being offered
	if failed != nil {
		return nil, failed
	}
	if err := s.repo.MarkGroupCancelled(ctx, groupID); err != nil {
		return nil, err
	}
	return s.GetGroup(ctx, recruiterID, groupID)
}

// expireStale is the hirer's reads marking places nobody took in time as expired; a booking for
// several workers whose search that ended gets its one end push here too
func (s *InstantWorkServiceImpl) expireStale(ctx context.Context, recruiterID primitive.ObjectID) error {
	if err := s.repo.ExpireStaleJobs(ctx, recruiterID); err != nil {
		return err
	}
	ids, err := s.repo.EndedGroupSearches(ctx, recruiterID)
	if err != nil {
		log.Printf("instant work: ended group searches for %s: %v", recruiterID.Hex(), err)
		return nil
	}
	if len(ids) > 0 {
		groups := make(map[primitive.ObjectID]bool, len(ids))
		for _, id := range ids {
			groups[id] = true
		}
		s.endGroupSearches(ctx, groups)
	}
	return nil
}

// endGroupSearches tells each hirer once when the search for their booking for several workers is
// over: how many of the workers were found
func (s *InstantWorkServiceImpl) endGroupSearches(ctx context.Context, groupIDs map[primitive.ObjectID]bool) {
	for id := range groupIDs {
		ended, err := s.repo.EndGroupSearch(ctx, id)
		if err != nil || !ended {
			if err != nil {
				log.Printf("instant work: ending group %s: %v", id.Hex(), err)
			}
			continue
		}
		g, err := s.repo.GetGroup(ctx, id)
		if err == nil && g != nil {
			g, err = s.fillGroup(ctx, g)
		}
		if err != nil || g == nil {
			continue
		}
		skill := ""
		if len(g.Jobs) > 0 {
			skill = s.skillLabel(ctx, g.Jobs[0].Skill)
		}
		// Places the hirer called off while still searching (no worker on them) aren't wanted any more
		wanted := g.WorkersWanted
		for _, j := range g.Jobs {
			if j.Status == JobStatusCancelled && j.CandidateID == nil {
				wanted--
			}
		}
		title := fmt.Sprintf("%d of %d workers found", g.WorkersFound, wanted)
		message := fmt.Sprintf("%d of %d workers are coming for your %s booking. We couldn't find the rest in time.",
			g.WorkersFound, wanted, skill)
		if g.WorkersFound == 0 {
			title = "No worker found"
			message = fmt.Sprintf("Nobody was free for your %s booking. Book again to try now.", skill)
		}
		s.notify(notification.CreateNotificationRequest{
			UserID:   g.RecruiterID,
			Type:     "instant_group_search_ended",
			Category: notification.CategoryJobs,
			Title:    title,
			Message:  message,
			Link:     "/instant-milega?mode=hire",
			Metadata: map[string]interface{}{"group_id": id.Hex(), "workers_found": g.WorkersFound, "workers_wanted": g.WorkersWanted},
		})
	}
}

// ---------------------------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------------------------

type groupRepository interface {
	CreateGroup(ctx context.Context, g *BookingGroup) error
	GetGroup(ctx context.Context, id primitive.ObjectID) (*BookingGroup, error)
	GroupJobs(ctx context.Context, id primitive.ObjectID) ([]InstantJob, error)
	LockGroup(ctx context.Context, id primitive.ObjectID) error
	EndGroupSearch(ctx context.Context, id primitive.ObjectID) (bool, error)
	EndedGroupSearches(ctx context.Context, recruiterID primitive.ObjectID) ([]primitive.ObjectID, error)
	ReopenGroupSearch(ctx context.Context, id primitive.ObjectID) error
	DropSiblingOffers(ctx context.Context, groupID, workerID primitive.ObjectID) ([]primitive.ObjectID, error)
	MarkGroupCancelled(ctx context.Context, id primitive.ObjectID) error
}

func (r *InstantWorkRepositoryImpl) CreateGroup(ctx context.Context, g *BookingGroup) error {
	if g.ID.IsZero() {
		g.ID = primitive.NewObjectID()
	}
	g.CreatedAt, g.stored = time.Now(), "searching"
	return r.conn(ctx).Exec(`INSERT INTO instant_booking_groups (id, recruiter_id, workers_wanted, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, g.ID.Hex(), g.RecruiterID.Hex(), g.WorkersWanted, g.CreatedAt, g.CreatedAt).Error
}

func (r *InstantWorkRepositoryImpl) GetGroup(ctx context.Context, id primitive.ObjectID) (*BookingGroup, error) {
	var rows []struct {
		ID            string
		RecruiterID   string
		WorkersWanted int
		Status        string
		CreatedAt     time.Time
	}
	if err := r.conn(ctx).Raw(`SELECT id, recruiter_id, workers_wanted, status, created_at FROM instant_booking_groups WHERE id = ?`,
		id.Hex()).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &BookingGroup{ID: id, RecruiterID: database.OID(row.RecruiterID), WorkersWanted: row.WorkersWanted,
		CreatedAt: row.CreatedAt, stored: row.Status}, nil
}

// GroupJobs is each worker's part of the booking, in the order they were made
func (r *InstantWorkRepositoryImpl) GroupJobs(ctx context.Context, id primitive.ObjectID) ([]InstantJob, error) {
	return r.jobsQuery(ctx, `SELECT `+jobColumns+` FROM instant_jobs WHERE group_id = ? ORDER BY id`, id.Hex())
}

// LockGroup holds the group's row until the transaction ends, so its parts make their offers one
// at a time and two parts can't ask the same worker at once
func (r *InstantWorkRepositoryImpl) LockGroup(ctx context.Context, id primitive.ObjectID) error {
	return r.conn(ctx).Exec(`SELECT 1 FROM instant_booking_groups WHERE id = ? FOR UPDATE`, id.Hex()).Error
}

// searchRanOut, on an instant_booking_groups row, is a search that ended with a place nobody
// took in time: no place still searching or waiting, and at least one expired
const searchRanOut = `status = 'searching'
	AND NOT EXISTS (SELECT 1 FROM instant_jobs j WHERE j.group_id = instant_booking_groups.id AND j.status IN ('DISPATCHING', 'SCHEDULED'))
	AND EXISTS (SELECT 1 FROM instant_jobs j WHERE j.group_id = instant_booking_groups.id AND j.status = 'EXPIRED')`

// EndGroupSearch marks a search that ran out as over. It says true only to the one call that
// moved it, so the hirer's push goes out once.
func (r *InstantWorkRepositoryImpl) EndGroupSearch(ctx context.Context, id primitive.ObjectID) (bool, error) {
	res := r.conn(ctx).Exec(`UPDATE instant_booking_groups SET status = 'ended', updated_at = now()
		WHERE id = ? AND `+searchRanOut, id.Hex())
	return res.RowsAffected > 0, res.Error
}

// EndedGroupSearches is the hirer's bookings for several workers whose search ran out and whose
// end push hasn't gone out
func (r *InstantWorkRepositoryImpl) EndedGroupSearches(ctx context.Context, recruiterID primitive.ObjectID) ([]primitive.ObjectID, error) {
	var ids []string
	if err := r.conn(ctx).Raw(`SELECT id FROM instant_booking_groups WHERE recruiter_id = ? AND `+searchRanOut,
		recruiterID.Hex()).Scan(&ids).Error; err != nil {
		return nil, err
	}
	out := make([]primitive.ObjectID, len(ids))
	for i, id := range ids {
		out[i] = database.OID(id)
	}
	return out, nil
}

// ReopenGroupSearch puts an ended search back to searching when one of its places searches again
// (a worker backed out), so that search's end gets its own push
func (r *InstantWorkRepositoryImpl) ReopenGroupSearch(ctx context.Context, id primitive.ObjectID) error {
	return r.conn(ctx).Exec(`UPDATE instant_booking_groups SET status = 'searching', updated_at = now()
		WHERE id = ? AND status = 'ended'`, id.Hex()).Error
}

// DropSiblingOffers takes back the live offers the worker holds on the booking's other places
// (they just took one), and says which places need their next offer
func (r *InstantWorkRepositoryImpl) DropSiblingOffers(ctx context.Context, groupID, workerID primitive.ObjectID) ([]primitive.ObjectID, error) {
	var ids []string
	if err := r.conn(ctx).Raw(`UPDATE instant_jobs SET offered_to = NULL, offer_expires_at = NULL, updated_at = now()
		WHERE group_id = ? AND offered_to = ? AND status = ? RETURNING id`,
		groupID.Hex(), workerID.Hex(), string(JobStatusDispatching)).Scan(&ids).Error; err != nil || len(ids) == 0 {
		return nil, err
	}
	if err := r.conn(ctx).Exec(`UPDATE instant_job_offers SET outcome = 'withdrawn', decided_at = now()
		WHERE job_id IN ? AND worker_id = ? AND outcome = 'pending'`, ids, workerID.Hex()).Error; err != nil {
		return nil, err
	}
	out := make([]primitive.ObjectID, len(ids))
	for i, id := range ids {
		out[i] = database.OID(id)
	}
	return out, nil
}

func (r *InstantWorkRepositoryImpl) MarkGroupCancelled(ctx context.Context, id primitive.ObjectID) error {
	return r.conn(ctx).Exec(`UPDATE instant_booking_groups SET status = 'cancelled', updated_at = now() WHERE id = ?`, id.Hex()).Error
}
