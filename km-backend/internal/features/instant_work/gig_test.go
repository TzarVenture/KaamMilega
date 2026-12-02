package instant_work

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBilledMinutes(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		worked time.Duration
		want   int
	}{
		{0, 60},                             // at least an hour
		{20 * time.Minute, 60},              // still the minimum
		{60 * time.Minute, 60},              // exactly an hour
		{61 * time.Minute, 75},              // then 15-minute steps, rounded up
		{90 * time.Minute, 90},              // on a step
		{95*time.Minute + time.Second, 105}, // part of a minute counts
		{20 * time.Hour, maxBilledMinutes},  // never more than 12 hours
	} {
		if got := billedMinutes(start, start.Add(c.worked)); got != c.want {
			t.Errorf("worked %s: billed %d, want %d", c.worked, got, c.want)
		}
	}
}

func TestGigAmount(t *testing.T) {
	hourly := &InstantJob{PayRate: 149, RateType: "hourly"}
	if got := gigAmountPaise(hourly, 105); got != 26075 {
		t.Fatalf("105 min at ₹149/h: %d paise", got)
	}
	flat := &InstantJob{PayRate: 500, RateType: "flat"}
	if got := gigAmountPaise(flat, 300); got != 50000 {
		t.Fatalf("flat job: %d paise", got)
	}
}

func TestCodesNeverInJSON(t *testing.T) {
	job := &InstantJob{Status: JobStatusAccepted, StartCode: "4821", EndCode: "9137"}
	b, _ := json.Marshal(job)
	if strings.Contains(string(b), "4821") || strings.Contains(string(b), "9137") {
		t.Fatalf("a code is in the job's JSON: %s", b)
	}
	// Only withCodes (the hirer's active job) shows them, one at a time
	withCodes(job)
	b, _ = json.Marshal(job)
	if !strings.Contains(string(b), `"start_code":"4821"`) || strings.Contains(string(b), "9137") {
		t.Fatalf("hirer's view: %s", b)
	}
	started := &InstantJob{Status: JobStatusInProgress, StartCode: "4821", EndCode: "9137"}
	withCodes(started)
	if started.Codes == nil || started.Codes.EndCode != "9137" || started.Codes.StartCode != "" {
		t.Fatalf("after start: %+v", started.Codes)
	}
	if len(newGigCode()) != 4 {
		t.Fatal("codes are 4 digits")
	}
}
