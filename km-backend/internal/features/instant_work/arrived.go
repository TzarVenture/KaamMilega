package instant_work

import (
	"context"
	"fmt"
	"math"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Arrival (G11): the worker taps "I've arrived" at the hirer's address. The booking stays ACCEPTED
// (billing starts only with the start code); the hirer is told and sees arrived_at.
//
// Proof of work (C01): new apps send the phone's GPS position with the tap. It must be within
// arrivalRadiusM of the booking's pin; the position, the distance and location_verified are saved.
// Old apps send nothing: the arrival is taken as before, unverified.

// arrivalRadiusM is how close to the booking's pin the worker must be, for the arrival and for photos
const arrivalRadiusM = 200.0

// maxVerifiedAccuracyM: a GPS fix the phone says is rougher than this doesn't verify the arrival
const maxVerifiedAccuracyM = 100.0

// ErrTooFar is the code behind every TooFarError, for errors.Is
var ErrTooFar = apperr.New("INSTANT_TOO_FAR", "you're too far from the booking's address")

// TooFarError says how far the worker is from the booking's pin. Its message carries the distance
// ("You're 850 m away ..."); the API also returns distance_m.
type TooFarError struct{ DistanceM float64 }

func (e *TooFarError) Error() string {
	return fmt.Sprintf("You're %d m away from the booking's address. Go within %d m and try again.",
		int(math.Round(e.DistanceM)), int(arrivalRadiusM))
}

func (e *TooFarError) Unwrap() error { return ErrTooFar }

// ArrivalGPS is the body of PUT /jobs/{id}/arrived. All of it is optional for old apps; new apps
// send lat and lng (accuracy_m when the phone gives it).
type ArrivalGPS struct {
	Lat       *float64 `json:"lat"`
	Lng       *float64 `json:"lng"`
	AccuracyM *float64 `json:"accuracy"`
}

// ArrivalInfo is the worker's arrival as the booking shows it
type ArrivalInfo struct {
	At        time.Time `json:"at"`
	Verified  bool      `json:"verified"`             // GPS put the worker within 200 m of the pin
	DistanceM *float64  `json:"distance_m,omitempty"` // from the pin, when GPS was sent
	Lat       *float64  `json:"lat,omitempty"`
	Lng       *float64  `json:"lng,omitempty"`
	AccuracyM *float64  `json:"accuracy_m,omitempty"`
}

// position checks a lat/lng pair: both missing is "no GPS" (ok false, no error), one missing or
// off the map is ErrInvalidLocation
func position(lat, lng *float64) (ok bool, err error) {
	if lat == nil && lng == nil {
		return false, nil
	}
	if lat == nil || lng == nil || !validCoord(lat, 90) || !validCoord(lng, 180) {
		return false, ErrInvalidLocation
	}
	return true, nil
}

// distanceM is the great-circle distance in metres between two points
func distanceM(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusM = 6371008.8
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusM * math.Asin(math.Min(1, math.Sqrt(a)))
}

// fromPin is the distance from the booking's pin to (lat, lng)
func fromPin(job *InstantJob, lat, lng float64) float64 {
	pinLng, pinLat := pointArgs(job.Location)
	return distanceM(pinLat, pinLng, lat, lng)
}

// arrivalFix is what MarkJobArrived saves about the position
type arrivalFix struct {
	Lat, Lng, AccuracyM, DistanceM *float64
	Verified                       bool
}

// MarkArrived records the worker's arrival once. A second tap returns the booking unchanged and
// tells the hirer nothing new. gps may be nil or empty (old apps).
func (s *InstantWorkServiceImpl) MarkArrived(ctx context.Context, candidateID, jobID primitive.ObjectID, gps *ArrivalGPS) (*InstantJob, error) {
	if gps == nil {
		gps = &ArrivalGPS{}
	}
	hasGPS, err := position(gps.Lat, gps.Lng)
	if err != nil {
		return nil, err
	}
	if gps.AccuracyM != nil && (math.IsNaN(*gps.AccuracyM) || *gps.AccuracyM < 0 || *gps.AccuracyM > 100_000) {
		gps.AccuracyM = nil
	}
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil || job.CandidateID == nil || *job.CandidateID != candidateID {
		return nil, ErrJobNotFound
	}
	if job.Status != JobStatusAccepted {
		return nil, ErrJobWrongState
	}
	if job.ArrivedAt != nil {
		return job, nil
	}
	var fix arrivalFix
	if hasGPS {
		d := fromPin(job, *gps.Lat, *gps.Lng)
		if d > arrivalRadiusM {
			return nil, &TooFarError{DistanceM: d}
		}
		// A rough fix (the phone says it could be more than 100 m off) is taken but not counted as proof
		verified := gps.AccuracyM == nil || *gps.AccuracyM <= maxVerifiedAccuracyM
		fix = arrivalFix{Lat: gps.Lat, Lng: gps.Lng, AccuracyM: gps.AccuracyM, DistanceM: &d, Verified: verified}
	}
	arrived, err := s.repo.MarkJobArrived(ctx, jobID, candidateID, fix)
	if err != nil {
		if err == ErrJobWrongState {
			// Lost a race: another tap got there first, or the booking moved on
			if now, gerr := s.repo.GetJobByID(ctx, jobID); gerr == nil && now != nil && now.Status == JobStatusAccepted && now.ArrivedAt != nil {
				return now, nil
			}
		}
		return nil, err
	}
	name, skill := firstName(arrived.CandidateName), s.skillLabel(ctx, arrived.Skill)
	msg := fmt.Sprintf("%s has arrived for your %s booking. Share the start code at the door.", name, skill)
	if fix.Verified {
		msg = fmt.Sprintf("%s has arrived for your %s booking (location verified). Share the start code at the door.", name, skill)
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   arrived.RecruiterID,
		ActorID:  &candidateID,
		Type:     "instant_job_arrived",
		Category: notification.CategoryJobs,
		Title:    "Worker has arrived",
		Message:  msg,
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": jobID.Hex(), "screen": "booking", "location_verified": fix.Verified},
	})
	return arrived, nil
}

// MarkJobArrived sets arrived_at on the worker's accepted job, only the first time, with the
// position the worker sent
func (r *InstantWorkRepositoryImpl) MarkJobArrived(ctx context.Context, jobID, candidateID primitive.ObjectID, fix arrivalFix) (*InstantJob, error) {
	return r.moveJob(ctx, `arrived_at = now(), arrival_lat = ?, arrival_lng = ?, arrival_accuracy_m = ?,
		arrival_distance_m = ?, location_verified = ?`,
		`id = ? AND candidate_id = ? AND status = ? AND arrived_at IS NULL`,
		ErrJobWrongState, fix.Lat, fix.Lng, fix.AccuracyM, fix.DistanceM, fix.Verified,
		jobID.Hex(), candidateID.Hex(), string(JobStatusAccepted))
}
