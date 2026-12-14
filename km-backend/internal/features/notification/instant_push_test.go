package notification

import (
	"regexp"
	"sort"
	"testing"
	"unicode"
)

func TestRenderInstantPicksLanguage(t *testing.T) {
	args := map[string]string{"name": "Ravi", "skill": "Plumber", "eta": "7"}
	title, body, ok := RenderInstant("claimed_eta", "en", args)
	if !ok || title != "Ravi is on the way" || body != "Accepted your Plumber booking. About 7 min away." {
		t.Fatalf("en: %q / %q", title, body)
	}
	title, body, _ = RenderInstant("claimed_eta", "hi", args)
	if title != "Ravi आ रहे हैं" || body != "आपकी Plumber बुकिंग स्वीकार कर ली है। लगभग 7 मिनट में पहुँचेंगे।" {
		t.Fatalf("hi: %q / %q", title, body)
	}
	// Languages without a translation yet fall back to English
	if title, _, _ := RenderInstant("claimed_eta", "mr", args); title != "Ravi is on the way" {
		t.Errorf("mr falls back to English, got %q", title)
	}
	if _, _, ok := RenderInstant("no_such_key", "en", args); ok {
		t.Error("unknown key must report !ok")
	}
}

func TestInstantRequestFillsEnglishTextAndKey(t *testing.T) {
	req := InstantRequest("cancelled_by_hirer", map[string]string{"skill": "Cook"}, CreateNotificationRequest{
		Metadata: map[string]interface{}{"job_id": "abc"},
	})
	if req.Type != "instant_job_cancelled" || req.Category != CategoryJobs {
		t.Errorf("type %q category %q", req.Type, req.Category)
	}
	if req.Title != "Kaam cancelled" || req.Message != "The customer cancelled the Cook kaam." {
		t.Errorf("text %q / %q", req.Title, req.Message)
	}
	if req.Metadata["msg"] != "cancelled_by_hirer" || req.Metadata["job_id"] != "abc" {
		t.Errorf("metadata %v", req.Metadata)
	}
	if a, ok := req.Metadata["msg_args"].(map[string]string); !ok || a["skill"] != "Cook" {
		t.Errorf("msg_args %v", req.Metadata["msg_args"])
	}
}

var placeholder = regexp.MustCompile(`\{[a-z_]+\}`)

func placeholders(s ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range s {
		for _, p := range placeholder.FindAllString(x, -1) {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Every push has natural Hindi, uses the same blanks in both languages, and never says "gig"
func TestInstantTableIsComplete(t *testing.T) {
	gig := regexp.MustCompile(`(?i)\bgig`)
	for key, p := range instantPushes {
		if p.Type == "" || p.En[0] == "" || p.En[1] == "" || p.Hi[0] == "" || p.Hi[1] == "" {
			t.Errorf("%s: missing type or text", key)
			continue
		}
		en, hi := placeholders(p.En[:]...), placeholders(p.Hi[:]...)
		if len(en) != len(hi) {
			t.Errorf("%s: blanks differ en %v hi %v", key, en, hi)
		} else {
			for i := range en {
				if en[i] != hi[i] {
					t.Errorf("%s: blanks differ en %v hi %v", key, en, hi)
					break
				}
			}
		}
		devanagari := false
		for _, r := range p.Hi[1] {
			if unicode.Is(unicode.Devanagari, r) {
				devanagari = true
				break
			}
		}
		if !devanagari {
			t.Errorf("%s: Hindi body is not in Devanagari", key)
		}
		for _, s := range append(p.En[:], p.Hi[:]...) {
			if gig.MatchString(s) {
				t.Errorf("%s: users never see the word gig: %q", key, s)
			}
		}
	}
}
