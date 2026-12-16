package instant_work

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Service areas in the admin: list, edit and switch on or off

const maxAreaRadiusKm = 200

var (
	ErrServiceAreaNotFound = apperr.New("SERVICE_AREA_NOT_FOUND", "We couldn't find that service area.")
	ErrServiceAreaInvalid  = apperr.New("SERVICE_AREA_INVALID", "Please check the name, the centre and the distance (up to 200 km).")
	ErrServiceAreaLast     = apperr.New("SERVICE_AREA_LAST", "This is the only area switched on. Switch another one on first: with none on, bookings would be taken everywhere.")
)

// AdminServiceArea is a service area with what only admins see
type AdminServiceArea struct {
	ServiceArea `gorm:"embedded"`
	Active      bool      `json:"active"`
	SortOrder   int       `json:"sort_order"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ServiceAreaChange is an admin's edit; nil leaves a field as it is
type ServiceAreaChange struct {
	Name      *string  `json:"name"`
	Lat       *float64 `json:"lat"`
	Lng       *float64 `json:"lng"`
	RadiusKm  *float64 `json:"radius_km"`
	Active    *bool    `json:"active"`
	SortOrder *int     `json:"sort_order"`
}

const adminAreaColumns = `code, name, lat::float8 AS lat, lng::float8 AS lng, radius_km::float8 AS radius_km, active, sort_order, updated_at`

func (r *InstantWorkRepositoryImpl) AllServiceAreas(ctx context.Context) ([]AdminServiceArea, error) {
	rows := []AdminServiceArea{}
	err := r.conn(ctx).Raw(`SELECT ` + adminAreaColumns + ` FROM instant_service_areas ORDER BY sort_order, name`).Scan(&rows).Error
	return rows, err
}

// UpdateServiceArea applies an edit and gives the area before and after it. The rows are locked,
// so two admins switching off the last two areas can't leave none on.
func (r *InstantWorkRepositoryImpl) UpdateServiceArea(ctx context.Context, code string, ch ServiceAreaChange) (before, after *AdminServiceArea, err error) {
	err = r.conn(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []AdminServiceArea
		if err := tx.Raw(`SELECT ` + adminAreaColumns + ` FROM instant_service_areas ORDER BY code FOR UPDATE`).Scan(&rows).Error; err != nil {
			return err
		}
		otherOn := false
		for i := range rows {
			if rows[i].Code == code {
				before = &rows[i]
			} else {
				otherOn = otherOn || rows[i].Active
			}
		}
		if before == nil {
			return ErrServiceAreaNotFound
		}
		next, err := ch.apply(*before)
		if err != nil {
			return err
		}
		if before.Active && !next.Active && !otherOn {
			return ErrServiceAreaLast
		}
		after = &AdminServiceArea{}
		return tx.Raw(`UPDATE instant_service_areas SET name = ?, lat = ?, lng = ?, radius_km = ?, active = ?, sort_order = ?
			WHERE code = ? RETURNING `+adminAreaColumns, next.Name, next.Lat, next.Lng, next.RadiusKm, next.Active, next.SortOrder, code).Scan(after).Error
	})
	return before, after, err
}

func (ch ServiceAreaChange) apply(a AdminServiceArea) (AdminServiceArea, error) {
	if ch.Name != nil {
		a.Name = strings.Join(strings.Fields(*ch.Name), " ")
	}
	if ch.Lat != nil {
		a.Lat = *ch.Lat
	}
	if ch.Lng != nil {
		a.Lng = *ch.Lng
	}
	if ch.RadiusKm != nil {
		a.RadiusKm = *ch.RadiusKm
	}
	if ch.Active != nil {
		a.Active = *ch.Active
	}
	if ch.SortOrder != nil {
		a.SortOrder = *ch.SortOrder
	}
	// Stored with two decimals, so anything under 0.01 km would round to nothing
	if n := utf8.RuneCountInString(a.Name); n == 0 || n > 80 || !validLocation(a.Lat, a.Lng) || a.RadiusKm < 0.01 || a.RadiusKm > maxAreaRadiusKm {
		return a, ErrServiceAreaInvalid
	}
	return a, nil
}

func (s *InstantWorkServiceImpl) AllServiceAreas(ctx context.Context) ([]AdminServiceArea, error) {
	return s.repo.AllServiceAreas(ctx)
}

func (s *InstantWorkServiceImpl) UpdateServiceArea(ctx context.Context, code string, ch ServiceAreaChange) (before, after *AdminServiceArea, err error) {
	return s.repo.UpdateServiceArea(ctx, code, ch)
}

// AdminServiceAreas is GET /api/admin/instant/service-areas
func (ctrl *InstantWorkController) AdminServiceAreas(c *fiber.Ctx) error {
	areas, err := ctrl.service.AllServiceAreas(c.Context())
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"data": areas})
}

// AdminUpdateServiceArea is PATCH /api/admin/instant/service-areas/:code
func (ctrl *InstantWorkController) AdminUpdateServiceArea(c *fiber.Ctx) error {
	var req ServiceAreaChange
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	before, after, err := ctrl.service.UpdateServiceArea(c.Context(), c.Params("code"), req)
	if err != nil {
		return fail(c, err)
	}
	access.Record(c, "service_area.update", "service_area", after.Code, before, after, "")
	return c.JSON(after)
}
