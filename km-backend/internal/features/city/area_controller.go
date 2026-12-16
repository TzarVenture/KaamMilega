package city

import (
	"km-backend/internal/access"
	"km-backend/internal/common/apperr"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ListAreas is the public list of a city's active areas; ?search= narrows it by name
func (c *CityController) ListAreas(ctx *fiber.Ctx) error { return c.listAreas(ctx, true) }

// AdminAreas is every area of a city, also the ones switched off
func (c *CityController) AdminAreas(ctx *fiber.Ctx) error { return c.listAreas(ctx, false) }

func (c *CityController) listAreas(ctx *fiber.Ctx, activeOnly bool) error {
	id, err := primitive.ObjectIDFromHex(ctx.Params("id"))
	if err != nil {
		return apperr.Respond(ctx, ErrCityNotFound)
	}
	areas, err := c.areas.List(ctx.Context(), id, AreaFilter{Search: ctx.Query("search"), ActiveOnly: activeOnly})
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"data": areas, "total": len(areas)})
}

func (c *CityController) AddArea(ctx *fiber.Ctx) error {
	id, err := primitive.ObjectIDFromHex(ctx.Params("id"))
	if err != nil {
		return apperr.Respond(ctx, ErrCityNotFound)
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	city, err := c.service.GetCity(ctx.Context(), id.Hex())
	if err == nil && city == nil {
		err = ErrCityNotFound
	}
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	area, err := c.areas.Add(ctx.Context(), id, req.Name)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	access.Record(ctx, "area.create", "area", area.ID.Hex(), nil, area, "")
	return ctx.Status(fiber.StatusCreated).JSON(area)
}

func (c *CityController) UpdateArea(ctx *fiber.Ctx) error {
	id, err := primitive.ObjectIDFromHex(ctx.Params("id"))
	if err != nil {
		return apperr.Respond(ctx, ErrAreaNotFound)
	}
	var req AreaChange
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	before, err := c.areas.FindArea(ctx.Context(), id)
	if err == nil && before == nil {
		err = ErrAreaNotFound
	}
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	after, err := c.areas.Update(ctx.Context(), id, req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	access.Record(ctx, "area.update", "area", id.Hex(), before, after, "")
	return ctx.JSON(after)
}
