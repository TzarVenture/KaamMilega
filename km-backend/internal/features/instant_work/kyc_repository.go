package instant_work

import (
	"context"
	"time"

	"km-backend/internal/database"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"gorm.io/gorm"
)

// KYCRepository stores worker KYC submissions and reviews (table app.instant_worker_kyc)
type KYCRepository interface {
	GetKYC(ctx context.Context, userID primitive.ObjectID) (*KYCRecord, error)
	// SaveSubmission writes a new submission as pending, replacing an earlier one that may be
	// resubmitted. It returns false when the current one may not be replaced (waiting or verified).
	SaveSubmission(ctx context.Context, rec *KYCRecord) (bool, error)
	// MoveKYC changes the status when it is still one of from; nil when it isn't
	MoveKYC(ctx context.Context, userID primitive.ObjectID, from []string, d KYCDecisionRow) (*KYCRecord, error)
	ListKYC(ctx context.Context, status string, limit, offset int) ([]KYCRecord, int64, error)
	ServiceKYCLevel(ctx context.Context, code string) (string, error)
	SetServiceKYCLevel(ctx context.Context, code, level string) (bool, error)
	// LastPassExpiry is when the worker's latest pass ran out (nil when they never had one)
	LastPassExpiry(ctx context.Context, userID primitive.ObjectID) (*time.Time, error)
}

// KYCDecisionRow is what a status change writes
type KYCDecisionRow struct {
	Status      string
	ReviewedBy  *primitive.ObjectID
	Reason      string
	ExpiresAt   *time.Time
	DLExpiresAt *time.Time
	Verifier    string
}

type kycRepository struct{ pg *gorm.DB }

func NewKYCRepository(pg *database.PostgresDB) KYCRepository { return &kycRepository{pg: pg.DB} }

func (r *kycRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.pg) }

const kycColumns = `user_id, status, id_type, id_last4, id_front_file, COALESCE(id_back_file, '') AS id_back_file,
	selfie_file, COALESCE(dl_last4, '') AS dl_last4, COALESCE(dl_front_file, '') AS dl_front_file,
	COALESCE(dl_back_file, '') AS dl_back_file, dl_expires_on, verifier, submitted_at, reviewed_at,
	COALESCE(reviewed_by, '') AS reviewed_by, COALESCE(reason, '') AS reason, expires_at, dl_expires_at, updated_at`

type kycRow struct {
	UserID      string
	Status      string
	IDType      string `gorm:"column:id_type"`
	IDLast4     string `gorm:"column:id_last4"`
	IDFrontFile string `gorm:"column:id_front_file"`
	IDBackFile  string `gorm:"column:id_back_file"`
	SelfieFile  string
	DLLast4     string     `gorm:"column:dl_last4"`
	DLFrontFile string     `gorm:"column:dl_front_file"`
	DLBackFile  string     `gorm:"column:dl_back_file"`
	DLExpiresOn *time.Time `gorm:"column:dl_expires_on"`
	Verifier    string
	SubmittedAt time.Time
	ReviewedAt  *time.Time
	ReviewedBy  string
	Reason      string
	ExpiresAt   *time.Time
	DLExpiresAt *time.Time `gorm:"column:dl_expires_at"`
	UpdatedAt   time.Time
}

func (row kycRow) toDomain() KYCRecord {
	uid, _ := primitive.ObjectIDFromHex(row.UserID)
	rec := KYCRecord{
		UserID: uid, Status: row.Status, IDType: row.IDType, IDLast4: row.IDLast4,
		IDFrontFile: row.IDFrontFile, IDBackFile: row.IDBackFile, SelfieFile: row.SelfieFile,
		DLLast4: row.DLLast4, DLFrontFile: row.DLFrontFile, DLBackFile: row.DLBackFile,
		Verifier: row.Verifier, SubmittedAt: row.SubmittedAt, ReviewedAt: row.ReviewedAt, Reason: row.Reason,
		ExpiresAt: row.ExpiresAt, DLExpiresAt: row.DLExpiresAt, UpdatedAt: row.UpdatedAt,
	}
	if row.DLExpiresOn != nil {
		rec.DLExpiresOn = row.DLExpiresOn.Format(time.DateOnly)
	}
	if row.ReviewedBy != "" {
		if id, err := primitive.ObjectIDFromHex(row.ReviewedBy); err == nil {
			rec.ReviewedBy = &id
		}
	}
	return rec
}

func (r *kycRepository) one(ctx context.Context, sql string, args ...interface{}) (*KYCRecord, error) {
	var rows []kycRow
	if err := r.conn(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := rows[0].toDomain()
	return &rec, nil
}

func (r *kycRepository) GetKYC(ctx context.Context, userID primitive.ObjectID) (*KYCRecord, error) {
	return r.one(ctx, `SELECT `+kycColumns+` FROM instant_worker_kyc WHERE user_id = ?`, userID.Hex())
}

func nullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *kycRepository) SaveSubmission(ctx context.Context, rec *KYCRecord) (bool, error) {
	var dlOn interface{}
	if rec.DLExpiresOn != "" {
		dlOn = rec.DLExpiresOn
	}
	// A verified record may be replaced only once it has expired
	res := r.conn(ctx).Exec(`INSERT INTO instant_worker_kyc AS k (user_id, status, id_type, id_last4, id_front_file,
			id_back_file, selfie_file, dl_last4, dl_front_file, dl_back_file, dl_expires_on, verifier)
		VALUES (?, 'pending', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET status = 'pending', id_type = EXCLUDED.id_type, id_last4 = EXCLUDED.id_last4,
			id_front_file = EXCLUDED.id_front_file, id_back_file = EXCLUDED.id_back_file, selfie_file = EXCLUDED.selfie_file,
			dl_last4 = EXCLUDED.dl_last4, dl_front_file = EXCLUDED.dl_front_file, dl_back_file = EXCLUDED.dl_back_file,
			dl_expires_on = EXCLUDED.dl_expires_on, verifier = EXCLUDED.verifier, submitted_at = now(),
			reviewed_at = NULL, reviewed_by = NULL, reason = NULL, expires_at = NULL, dl_expires_at = NULL, updated_at = now()
		WHERE k.status IN ('rejected', 'resubmission_required') OR (k.status = 'verified' AND k.expires_at <= now())`,
		rec.UserID.Hex(), rec.IDType, rec.IDLast4, rec.IDFrontFile, nullIfEmpty(rec.IDBackFile), rec.SelfieFile,
		nullIfEmpty(rec.DLLast4), nullIfEmpty(rec.DLFrontFile), nullIfEmpty(rec.DLBackFile), dlOn, rec.Verifier)
	return res.RowsAffected > 0, res.Error
}

func (r *kycRepository) MoveKYC(ctx context.Context, userID primitive.ObjectID, from []string, d KYCDecisionRow) (*KYCRecord, error) {
	var reviewer interface{}
	if d.ReviewedBy != nil {
		reviewer = d.ReviewedBy.Hex()
	}
	reviewed := `reviewed_at = now(), reviewed_by = ?`
	return r.one(ctx, `UPDATE instant_worker_kyc SET status = ?, `+reviewed+`, reason = ?, expires_at = ?, dl_expires_at = ?,
			verifier = COALESCE(NULLIF(?, ''), verifier), updated_at = now()
		WHERE user_id = ? AND status IN ? RETURNING `+kycColumns,
		d.Status, reviewer, nullIfEmpty(d.Reason), d.ExpiresAt, d.DLExpiresAt, d.Verifier, userID.Hex(), from)
}

func (r *kycRepository) ListKYC(ctx context.Context, status string, limit, offset int) ([]KYCRecord, int64, error) {
	where, args := `TRUE`, []interface{}{}
	switch status {
	case "":
	case KYCExpired:
		where = `status = 'verified' AND expires_at <= now()`
	case KYCVerified:
		where = `status = 'verified' AND expires_at > now()`
	default:
		where, args = `status = ?`, append(args, status)
	}
	var total int64
	if err := r.conn(ctx).Raw(`SELECT count(*) FROM instant_worker_kyc WHERE `+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []kycRow
	if err := r.conn(ctx).Raw(`SELECT `+kycColumns+` FROM instant_worker_kyc WHERE `+where+
		` ORDER BY submitted_at LIMIT ? OFFSET ?`, append(args, limit, offset)...).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]KYCRecord, len(rows))
	for i, row := range rows {
		out[i] = row.toDomain()
	}
	return out, total, nil
}

func (r *kycRepository) ServiceKYCLevel(ctx context.Context, code string) (string, error) {
	var levels []string
	if err := r.conn(ctx).Raw(`SELECT kyc_level FROM instant_services WHERE code = ?`, code).Scan(&levels).Error; err != nil {
		return "", err
	}
	if len(levels) == 0 {
		return KYCLevelFull, nil
	}
	return levels[0], nil
}

func (r *kycRepository) SetServiceKYCLevel(ctx context.Context, code, level string) (bool, error) {
	res := r.conn(ctx).Exec(`UPDATE instant_services SET kyc_level = ? WHERE code = ?`, level, code)
	return res.RowsAffected > 0, res.Error
}

func (r *kycRepository) LastPassExpiry(ctx context.Context, userID primitive.ObjectID) (*time.Time, error) {
	var at []time.Time
	if err := r.conn(ctx).Raw(`SELECT max(expires_at) FROM instant_passes WHERE user_id = ? AND expires_at <= now() HAVING max(expires_at) IS NOT NULL`,
		userID.Hex()).Scan(&at).Error; err != nil {
		return nil, err
	}
	if len(at) == 0 {
		return nil, nil
	}
	return &at[0], nil
}
