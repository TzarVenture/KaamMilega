package file

import (
	"km-backend/internal/access"

	"path/filepath"

	"km-backend/internal/config"
	"km-backend/internal/storage"

	"github.com/gofiber/fiber/v2"
)

type FileApi struct {
	controller *FileController
	chunked    *ChunkedUploads
	config     *config.Config
}

func NewFileApi(controller *FileController, chunked *ChunkedUploads, config *config.Config) *FileApi {
	return &FileApi{
		controller: controller,
		chunked:    chunked,
		config:     config,
	}
}

func (h *FileApi) Setup(app *fiber.App) {
	safeHeaders := fiber.Static{
		ModifyResponse: func(c *fiber.Ctx) error {
			setSafeFileHeaders(c)
			return nil
		},
	}

	// Files saved on the server's disk before cloud storage (from .env FS_URL)
	app.Static(h.config.FSURL, h.config.FSPath, safeHeaders)
	app.Get("/api/files/download/:id", h.controller.DownloadFile)

	// Local storage driver (development): public media, and private files behind signed links
	if _, ok := storage.AsLocal(h.controller.Storage); ok {
		root := filepath.Join(filepath.Dir(h.config.FSPath), "media")
		app.Static(storage.LocalPublicPrefix, filepath.Join(root, string(storage.Public)), safeHeaders)
		app.Get(storage.LocalPrivatePrefix+"/*", h.controller.ServeLocalPrivate)
	}

	// Signed-in routes. The admin area uses them too (uploads for ads, courses and events; links to
	// private files such as KYC photos), with the staff sign-in: see access.MemberOrStaff.
	auth := access.MemberOrStaff(h.config.JWTSecret)
	app.Post("/api/files/upload", auth, h.controller.UploadFile)
	app.Get("/api/files/:id/link", auth, h.controller.FileLink)

	// Large files (videos) in parts
	app.Post("/api/files/multipart", auth, h.chunked.StartHandler)
	app.Put("/api/files/multipart/:id/parts/:n", auth, h.chunked.PutPartHandler)
	app.Post("/api/files/multipart/:id/complete", auth, h.chunked.CompleteHandler)
	app.Delete("/api/files/multipart/:id", auth, h.chunked.CancelHandler)
	app.Get("/api/files/videos/:id", auth, h.chunked.VideoStatusHandler)
}
