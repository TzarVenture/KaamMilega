package job

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"km-backend/internal/database"
)

type JobRepository interface {
	Create(ctx context.Context, job *Job) (*Job, error)
	FindByID(ctx context.Context, id string) (*Job, error)
	FindAll(ctx context.Context, filter JobFilter) ([]Job, int64, error)
	Count(ctx context.Context, filter JobFilter) (int64, error)
	FindByRecruiter(ctx context.Context, recruiterID string) ([]Job, error)
	Update(ctx context.Context, id string, job *Job) (*Job, error)
	Delete(ctx context.Context, id string) error
	CountByStatus(ctx context.Context, recruiterID string) (map[string]int, error)
}

type JobRepositoryImpl struct {
	db      *database.MongodbDB
	jobColl *mongo.Collection
}

func NewJobRepository(db *database.MongodbDB) JobRepository {
	jobs := db.DB.Collection("jobs")
	database.SyncIndexesInBackground(jobs, []mongo.IndexModel{
		{Keys: bson.D{{Key: "created_at", Value: -1}}},                                  // job listings, newest first
		{Keys: bson.D{{Key: "recruiter_id", Value: 1}, {Key: "created_at", Value: -1}}}, // a recruiter's own posts
	})
	return &JobRepositoryImpl{
		db:      db,
		jobColl: jobs,
	}
}

func (r *JobRepositoryImpl) Create(ctx context.Context, job *Job) (*Job, error) {
	job.CreatedAt = time.Now()
	job.UpdatedAt = time.Now()
	res, err := r.jobColl.InsertOne(ctx, job)
	if err != nil {
		return nil, err
	}
	job.ID = res.InsertedID.(primitive.ObjectID)
	return job, nil
}

func (r *JobRepositoryImpl) FindByID(ctx context.Context, id string) (*Job, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	var job Job
	err = r.jobColl.FindOne(ctx, bson.M{"_id": oid}).Decode(&job)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil // Not found
		}
		return nil, err
	}
	return &job, nil
}

// listFilter turns the public job-list filters into a Mongo query. Every condition goes in one $and list.
func listFilter(filter JobFilter) bson.M {
	andConditions := []bson.M{}

	// Search
	if filter.Search != "" {
		regex := bson.M{"$regex": regexp.QuoteMeta(filter.Search), "$options": "i"}
		andConditions = append(andConditions, bson.M{"$or": []bson.M{
			{"title": regex},
			{"description": regex},
			{"company": regex},
			{"location": regex},
			{"city_name": regex},
			{"area_name": regex},
		}})
	}

	// City IDs / Names
	if len(filter.CityIDs) > 0 {
		var oids []primitive.ObjectID
		var names []string
		for _, id := range filter.CityIDs {
			trimmed := strings.TrimSpace(id)
			if oid, err := primitive.ObjectIDFromHex(trimmed); err == nil {
				oids = append(oids, oid)
			} else if trimmed != "" {
				names = append(names, trimmed)
			}
		}

		cityOr := []bson.M{}
		if len(oids) > 0 {
			cityOr = append(cityOr, bson.M{"city_id": bson.M{"$in": oids}})
		}
		for _, n := range names {
			like := bson.M{"$regex": regexp.QuoteMeta(n), "$options": "i"}
			byName := []bson.M{{"city_name": like}, {"location": like}, {"area_name": like}}
			// A name we know also finds the city's jobs by id, whatever the city was called when
			// they were posted, and leaves out a different city with a longer name
			known := filter.NamedCities[n]
			if len(known.IDs) > 0 {
				byName = append(byName, bson.M{"city_id": bson.M{"$in": known.IDs}})
			}
			if len(known.Others) > 0 {
				cityOr = append(cityOr, bson.M{"$or": byName, "city_id": bson.M{"$nin": known.Others}})
			} else {
				cityOr = append(cityOr, byName...)
			}
		}

		if len(cityOr) > 0 {
			andConditions = append(andConditions, bson.M{"$or": cityOr})
		}
	}

	// Areas
	if len(filter.AreaIDs) > 0 {
		oids := []primitive.ObjectID{}
		for _, id := range filter.AreaIDs {
			if oid, err := primitive.ObjectIDFromHex(strings.TrimSpace(id)); err == nil {
				oids = append(oids, oid)
			}
		}
		andConditions = append(andConditions, bson.M{"area_id": bson.M{"$in": oids}})
	}

	// Job Types
	if len(filter.JobTypes) > 0 {
		jobTypeOr := []bson.M{}
		for _, jt := range filter.JobTypes {
			jobTypeOr = append(jobTypeOr, bson.M{"job_type": bson.M{"$regex": regexp.QuoteMeta(jt), "$options": "i"}})
		}
		if len(jobTypeOr) > 0 {
			andConditions = append(andConditions, bson.M{"$or": jobTypeOr})
		}
	}

	// Genders: a gender keeps jobs for that gender and jobs open to anyone ("Male" must not match "Female")
	if len(filter.Genders) > 0 {
		gendersOr := []bson.M{
			{"gender": bson.M{"$exists": false}},
			{"gender": primitive.Regex{Pattern: `^\s*(any|all|both)?\s*$`, Options: "i"}},
		}
		for _, g := range filter.Genders {
			if g = strings.TrimSpace(g); g != "" {
				gendersOr = append(gendersOr, bson.M{"gender": primitive.Regex{Pattern: "^\\s*" + regexp.QuoteMeta(g) + "\\s*$", Options: "i"}})
			}
		}
		andConditions = append(andConditions, bson.M{"$or": gendersOr})
	}

	// Education
	if len(filter.Education) > 0 {
		eduOr := []bson.M{}
		for _, e := range filter.Education {
			e = strings.TrimSpace(e)
			pattern := regexp.QuoteMeta(e)
			if strings.HasPrefix(e, "^") { // "^graduation": starts with, so "post graduation" is left out
				pattern = "^" + regexp.QuoteMeta(strings.TrimSpace(e[1:]))
			}
			if pattern == "" || pattern == "^" {
				continue
			}
			eduOr = append(eduOr, bson.M{"education": bson.M{"$regex": pattern, "$options": "i"}})
		}
		if len(eduOr) > 0 {
			// Jobs that ask for no particular qualification are open to everyone
			eduOr = append(eduOr, bson.M{"education": bson.M{"$in": []interface{}{"", nil}}})
			andConditions = append(andConditions, bson.M{"$or": eduOr})
		}
	}

	// Salary
	if filter.SalaryMin != nil {
		andConditions = append(andConditions, bson.M{"salary_max": bson.M{"$gte": *filter.SalaryMin}})
	}
	if filter.SalaryMax != nil {
		andConditions = append(andConditions, bson.M{"salary_min": bson.M{"$lte": *filter.SalaryMax}})
	}

	// One company's jobs
	if oid, err := primitive.ObjectIDFromHex(strings.TrimSpace(filter.RecruiterID)); err == nil {
		andConditions = append(andConditions, bson.M{"recruiter_id": oid})
	}

	// Jobs of a deactivated or pending-deletion recruiter account are hidden (internal/features/account)
	andConditions = append(andConditions, bson.M{"hidden_by_account": bson.M{"$ne": true}})
	andConditions = append(andConditions, bson.M{"status": bson.M{"$ne": "Deleted"}})
	if cond := statusCondition(filter.Status); cond != nil {
		andConditions = append(andConditions, cond)
	}
	if filter.PublicOnly {
		andConditions = append(andConditions, bson.M{"status": bson.M{"$not": notOpenStatus}})
	}

	// The job seeker's own experience: the job's minimum is met and its maximum (if any) not passed
	if filter.Experience != nil {
		x := *filter.Experience
		andConditions = append(andConditions, bson.M{"experience_min": bson.M{"$lte": x}})
		andConditions = append(andConditions, bson.M{"$or": []bson.M{
			{"experience_max": bson.M{"$gte": x}},
			{"experience_max": bson.M{"$lte": 0}},
			{"experience_max": bson.M{"$exists": false}},
		}})
	}

	// Posted in the last N days
	if filter.PostedWithinDays > 0 {
		andConditions = append(andConditions, bson.M{"created_at": bson.M{"$gte": time.Now().AddDate(0, 0, -filter.PostedWithinDays)}})
	}

	// Exactly these jobs (saved jobs)
	if len(filter.IDs) > 0 {
		oids := make([]primitive.ObjectID, 0, len(filter.IDs))
		for _, id := range filter.IDs {
			if oid, err := primitive.ObjectIDFromHex(strings.TrimSpace(id)); err == nil {
				oids = append(oids, oid)
			}
		}
		andConditions = append(andConditions, bson.M{"_id": bson.M{"$in": oids}})
	}

	// Experience
	if filter.ExperienceMin != nil {
		andConditions = append(andConditions, bson.M{"experience_max": bson.M{"$gte": *filter.ExperienceMin}})
	}
	if filter.ExperienceMax != nil {
		andConditions = append(andConditions, bson.M{"experience_min": bson.M{"$lte": *filter.ExperienceMax}})
	}

	return bson.M{"$and": andConditions}
}

// Count returns how many listed jobs match the filter
func (r *JobRepositoryImpl) Count(ctx context.Context, filter JobFilter) (int64, error) {
	return r.jobColl.CountDocuments(ctx, listFilter(filter))
}

func (r *JobRepositoryImpl) FindAll(ctx context.Context, filter JobFilter) ([]Job, int64, error) {
	bsonFilter := listFilter(filter)

	// Newest first, or highest pay first
	sort := bson.D{{Key: "created_at", Value: -1}}
	if filter.Sort == "salary" {
		sort = bson.D{{Key: "salary_max", Value: -1}, {Key: "salary_min", Value: -1}, {Key: "created_at", Value: -1}}
	}
	opts := options.Find().SetSort(sort)

	total, err := r.jobColl.CountDocuments(ctx, bsonFilter)
	if err != nil {
		return nil, 0, err
	}

	if filter.Limit > 0 {
		opts.SetLimit(int64(filter.Limit))
		if filter.Page > 1 {
			opts.SetSkip(int64((filter.Page - 1) * filter.Limit))
		}
	}

	cursor, err := r.jobColl.Find(ctx, bsonFilter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var jobs []Job = make([]Job, 0)
	if err = cursor.All(ctx, &jobs); err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (r *JobRepositoryImpl) FindByRecruiter(ctx context.Context, recruiterID string) ([]Job, error) {
	oid, err := primitive.ObjectIDFromHex(recruiterID)
	if err != nil {
		return nil, err
	}

	filter := bson.M{
		"recruiter_id": oid,
		"status":       bson.M{"$ne": "Deleted"},
	}
	opts := options.Find().SetSort(bson.M{"created_at": -1})

	cursor, err := r.jobColl.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var jobs []Job = make([]Job, 0)
	if err = cursor.All(ctx, &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *JobRepositoryImpl) Update(ctx context.Context, id string, job *Job) (*Job, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	job.UpdatedAt = time.Now()

	update := bson.M{
		"$set": bson.M{
			"title":          job.Title,
			"description":    job.Description,
			"company":        job.Company,
			"location":       job.Location,
			"city_id":        job.CityID,
			"city_name":      job.CityName,
			"area_id":        job.AreaID,
			"area_name":      job.AreaName,
			"salary_min":     job.SalaryMin,
			"salary_max":     job.SalaryMax,
			"salary_range":   job.SalaryRange, // Keep if updated
			"job_type":       job.JobType,
			"gender":         job.Gender,
			"education":      job.Education,
			"requirements":   job.Requirements,
			"we_offer":       job.WeOffer,
			"experience_min": job.ExperienceMin,
			"experience_max": job.ExperienceMax,
			"experience":     job.Experience,
			"status":         job.Status,
			"updated_at":     job.UpdatedAt,
		},
	}

	_, err = r.jobColl.UpdateOne(ctx, bson.M{"_id": oid}, update)
	if err != nil {
		return nil, err
	}

	// fetch updated job
	return r.FindByID(ctx, id)
}

func (r *JobRepositoryImpl) Delete(ctx context.Context, id string) error {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return err
	}
	update := bson.M{
		"$set": bson.M{
			"status":     "Deleted",
			"updated_at": time.Now(),
		},
	}
	_, err = r.jobColl.UpdateOne(ctx, bson.M{"_id": oid}, update)
	return err
}

// Stored statuses that mean a job is not taking applications (any letter case)
var (
	pausedStatus  = primitive.Regex{Pattern: `^\s*(paused|on ?hold|hold)\s*$`, Options: "i"}
	closedStatus  = primitive.Regex{Pattern: `^\s*(closed|expired|filled)\s*$`, Options: "i"}
	notOpenStatus = primitive.Regex{Pattern: `^\s*(paused|on ?hold|hold|closed|expired|filled)\s*$`, Options: "i"}
)

// statusCondition picks one status group (see CanonicalStatus); nil means every status
func statusCondition(group string) bson.M {
	switch strings.ToLower(strings.TrimSpace(group)) {
	case "open":
		return bson.M{"status": bson.M{"$not": notOpenStatus}}
	case "paused":
		return bson.M{"status": pausedStatus}
	case "closed":
		return bson.M{"status": closedStatus}
	}
	return nil
}

// CountByStatus counts an employer's jobs in each status group
func (r *JobRepositoryImpl) CountByStatus(ctx context.Context, recruiterID string) (map[string]int, error) {
	oid, err := primitive.ObjectIDFromHex(recruiterID)
	if err != nil {
		return nil, err
	}
	cur, err := r.jobColl.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"recruiter_id": oid, "status": bson.M{"$ne": "Deleted"}}}},
		{{Key: "$group", Value: bson.M{"_id": "$status", "n": bson.M{"$sum": 1}}}},
	})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []struct {
		Status string `bson:"_id"`
		N      int    `bson:"n"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	counts := map[string]int{"all": 0, "open": 0, "paused": 0, "closed": 0}
	for _, row := range rows {
		counts["all"] += row.N
		switch CanonicalStatus(row.Status) {
		case StatusPaused:
			counts["paused"] += row.N
		case StatusClosed:
			counts["closed"] += row.N
		default:
			counts["open"] += row.N
		}
	}
	return counts, nil
}
