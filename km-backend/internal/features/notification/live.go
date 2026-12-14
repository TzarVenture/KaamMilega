package notification

import (
	"context"
	"errors"
	"sync/atomic"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Live booking tracker: the hirer's iOS Live Activity and Android ongoing notification, kept up
// to date while the worker travels and works. These are not in-app notifications: nothing is
// added to the bell list.

// Live tracker statuses, in order
const (
	LiveSearching = "searching" // the worker dropped out; finding another
	LiveOnTheWay  = "on_the_way"
	LiveArriving  = "arriving"
	LiveArrived   = "arrived"
	LiveStarted   = "started"
	LiveFinished  = "finished"
	LiveCancelled = "cancelled"
)

// LiveSteps is the tracker's progress bar: on the way, arrived, started, finished
const LiveSteps = 4

// LiveStep is the progress step a status lights up to (0 for none)
func LiveStep(status string) int {
	switch status {
	case LiveOnTheWay, LiveArriving:
		return 1
	case LiveArrived:
		return 2
	case LiveStarted:
		return 3
	case LiveFinished:
		return 4
	}
	return 0
}

// LiveUpdate is the booking's state for the hirer's tracker
type LiveUpdate struct {
	JobID           primitive.ObjectID
	HirerID         primitive.ObjectID
	Status          string
	EtaMinutes      int // 0 when unknown
	WorkerFirstName string
	WorkerPhoto     string // https link, or "" (the app shows the first letter)
	End             bool   // finished or cancelled: the tracker closes
}

// LiveSender sends tracker updates (the push package, installed at startup)
type LiveSender interface {
	// SendLive must not block; ETA-only updates are throttled to one a minute per booking
	SendLive(u LiveUpdate)
	// SaveLiveActivityToken keeps the iOS Live Activity push token the app started for a booking
	SaveLiveActivityToken(ctx context.Context, jobID, userID primitive.ObjectID, activityToken, deviceToken string) error
}

// ErrLiveOff: no live sender installed (push not set up)
var ErrLiveOff = errors.New("live updates are not available")

var liveSender atomic.Value // holds LiveSender

// SetLiveSender installs the live sender (called once from main through fx)
func SetLiveSender(l LiveSender) {
	if l != nil {
		liveSender.Store(l)
	}
}

// DispatchLive sends u when a live sender is installed
func DispatchLive(u LiveUpdate) {
	if l, ok := liveSender.Load().(LiveSender); ok {
		l.SendLive(u)
	}
}

// SaveLiveActivityToken stores the token through the installed live sender
func SaveLiveActivityToken(ctx context.Context, jobID, userID primitive.ObjectID, activityToken, deviceToken string) error {
	l, ok := liveSender.Load().(LiveSender)
	if !ok {
		return ErrLiveOff
	}
	return l.SaveLiveActivityToken(ctx, jobID, userID, activityToken, deviceToken)
}
