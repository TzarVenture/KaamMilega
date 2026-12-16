package jobalert

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestScoreNeedsSkillOrHeadlineMatch(t *testing.T) {
	c := candidate{City: "Pune", Headline: "Electrician", Skills: []string{"Wiring", "Solar Panel Installation"}}
	cases := []struct {
		job  jobDoc
		want bool
	}{
		{jobDoc{Title: "Electrician", CityName: "Mumbai"}, true},
		{jobDoc{Title: "Site Technician", Requirements: []string{"solar panel installation experience"}, CityName: "Pune"}, true},
		{jobDoc{Title: "Delivery Partner", CityName: "Pune"}, false}, // same city alone isn't a match
		{jobDoc{Title: "Rewiring specialist"}, false},                // whole words only
	}
	for _, tc := range cases {
		if got := score(c, tc.job) > 0; got != tc.want {
			t.Errorf("%q in %s: match=%v, want %v", tc.job.Title, tc.job.CityName, got, tc.want)
		}
	}
}

func TestPickRanksLocalAndLimits(t *testing.T) {
	c := candidate{City: "Pune", Skills: []string{"Driving"}}
	now := time.Now()
	var jobs []jobDoc
	for i := 0; i < 8; i++ {
		jobs = append(jobs, jobDoc{Title: "Driving job", CityName: "Delhi", CreatedAt: now.Add(-time.Duration(i) * time.Hour)})
	}
	local := jobDoc{Title: "Driving job", CityName: "pune", CreatedAt: now.Add(-48 * time.Hour)}
	jobs = append(jobs, local)

	got := pick(c, jobs)
	if len(got) != maxJobsPerEmail {
		t.Fatalf("picked %d, want %d", len(got), maxJobsPerEmail)
	}
	if got[0].CityName != "pune" {
		t.Errorf("local job should rank first, got %q", got[0].CityName)
	}
}

func TestSalaryText(t *testing.T) {
	cases := map[[2]int]string{
		{15000, 20000}: "₹15,000 – ₹20,000 / month",
		{120000, 0}:    "₹1,20,000 / month",
		{0, 9000}:      "Up to ₹9,000 / month",
		{0, 0}:         "",
	}
	for in, want := range cases {
		if got := salaryText(in[0], in[1]); got != want {
			t.Errorf("salaryText(%d, %d) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestFollowedCompanyJobsAlwaysQualify(t *testing.T) {
	followed := primitive.NewObjectID()
	c := candidate{City: "Pune", Skills: []string{"Driving"}, Following: map[primitive.ObjectID]bool{followed: true}}
	other := jobDoc{Title: "Accountant", RecruiterID: primitive.NewObjectID()}
	fromFollowed := jobDoc{Title: "Accountant", RecruiterID: followed}
	skillMatch := jobDoc{Title: "Driving job", CityName: "Pune", RecruiterID: primitive.NewObjectID()}

	if score(c, other) != 0 {
		t.Error("an unrelated job from a company they don't follow matched")
	}
	got := pick(c, []jobDoc{skillMatch, other, fromFollowed})
	if len(got) != 2 || got[0].RecruiterID != followed {
		t.Fatalf("picked %+v; want the followed company's job first, then the skill match", got)
	}
}

func TestPreferredAreasRankJobs(t *testing.T) {
	noida, gurugram := primitive.NewObjectID(), primitive.NewObjectID()
	sector1, sector2 := primitive.NewObjectID(), primitive.NewObjectID()
	c := candidate{City: "Gurgaon", CityIDs: []primitive.ObjectID{gurugram}, Skills: []string{"Driving"},
		PreferredAreas: []preferredArea{{AreaID: sector1, CityID: noida}}}
	job := func(title, cityName string, cityID primitive.ObjectID, areaID *primitive.ObjectID) jobDoc {
		return jobDoc{Title: title, CityName: cityName, CityID: cityID, AreaID: areaID}
	}
	inArea := score(c, job("Driving", "Noida", noida, &sector1))
	inAreaCity := score(c, job("Driving", "Noida", noida, &sector2))
	inCity := score(c, job("Driving", "Gurugram", gurugram, nil))
	far := score(c, job("Driving", "Pune", primitive.NewObjectID(), nil))
	if !(inArea > inAreaCity && inAreaCity == inCity && inCity > far && far > 0) {
		t.Errorf("area %d, area's city %d, own city %d, far %d", inArea, inAreaCity, inCity, far)
	}
	if s := score(c, job("Accountant", "Noida", noida, &sector1)); s != 0 {
		t.Errorf("a job in a preferred area still has to fit the person: %d", s)
	}
	// Thane was a city of its own; it is now an area of Mumbai
	thane := candidate{City: "Thane", Skills: []string{"Driving"}}
	if score(thane, jobDoc{Title: "Driving", CityName: "Mumbai", AreaName: "Thane"}) <= score(thane, jobDoc{Title: "Driving", CityName: "Mumbai"}) {
		t.Error("a job in the area named like the person's city counts as local")
	}
}
