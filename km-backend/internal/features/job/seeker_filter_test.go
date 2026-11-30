package job

import (
	"regexp"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// genderMatches runs the gender conditions of a list filter against one stored value
func genderMatches(t *testing.T, f bson.M, stored string) bool {
	t.Helper()
	for _, cond := range f["$and"].([]bson.M) {
		ors, ok := cond["$or"].([]bson.M)
		if !ok {
			continue
		}
		isGender := false
		for _, o := range ors {
			if _, ok := o["gender"]; ok {
				isGender = true
			}
		}
		if !isGender {
			continue
		}
		for _, o := range ors {
			if re, ok := o["gender"].(primitive.Regex); ok {
				if regexp.MustCompile("(?i)" + re.Pattern).MatchString(stored) {
					return true
				}
			}
		}
		return false
	}
	t.Fatal("no gender condition")
	return false
}

func TestGenderFilterKeepsAnyoneJobs(t *testing.T) {
	f := listFilter(JobFilter{Genders: []string{"Male"}})
	for stored, want := range map[string]bool{"Male": true, "male": true, "Female": false, "": true, "Any": true} {
		if got := genderMatches(t, f, stored); got != want {
			t.Errorf("Male filter on job gender %q = %v, want %v", stored, got, want)
		}
	}
}

func TestSeekerExperienceFilter(t *testing.T) {
	three := 3
	f := listFilter(JobFilter{Experience: &three})
	var minOK, maxOr bool
	for _, cond := range f["$and"].([]bson.M) {
		if m, ok := cond["experience_min"].(bson.M); ok && m["$lte"] == 3 {
			minOK = true
		}
		if ors, ok := cond["$or"].([]bson.M); ok {
			for _, o := range ors {
				if m, ok := o["experience_max"].(bson.M); ok && m["$gte"] == 3 {
					maxOr = true
				}
			}
		}
	}
	if !minOK || !maxOr {
		t.Fatalf("experience 3 must need min <= 3 and max >= 3 (or no max): %v", f)
	}
}
