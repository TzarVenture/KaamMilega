package instant_work

import (
	"testing"
	"time"
)

func TestTTLCache(t *testing.T) {
	var c ttlCache[string, *TravelInfo]
	now := time.Now()
	if _, ok := c.get("a", now, time.Minute); ok {
		t.Fatal("empty cache returned a value")
	}
	c.put("a", &TravelInfo{EtaMinutes: 7}, now)
	if v, ok := c.get("a", now.Add(59*time.Second), time.Minute); !ok || v.EtaMinutes != 7 {
		t.Fatalf("inside the ttl: %v %v", v, ok)
	}
	if _, ok := c.get("a", now.Add(time.Minute), time.Minute); ok {
		t.Fatal("value outlived its ttl")
	}
	c.put("failed", nil, now) // a remembered Google failure
	if v, ok := c.get("failed", now, time.Minute); !ok || v != nil {
		t.Fatalf("remembered failure: %v %v", v, ok)
	}
}
