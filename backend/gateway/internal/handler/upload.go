package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/vaniakarlita/ay-com/backend/gateway/internal/storage"
)

const maxUploadBytes = 2 << 20
const maxMediaBytes = 15 << 20

var allowedImages = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

var allowedChatMedia = map[string]struct {
	ext       string
	mediaType string
}{
	"image/jpeg": {ext: ".jpg", mediaType: "image"},
	"image/png":  {ext: ".png", mediaType: "image"},
	"image/gif":  {ext: ".gif", mediaType: "gif"},
	"image/webp": {ext: ".webp", mediaType: "image"},
	"video/mp4":  {ext: ".mp4", mediaType: "video"},
	"video/webm": {ext: ".webm", mediaType: "video"},
}

type Storage interface {
	Enabled() bool
	Upload(ctx context.Context, path, contentType string, data []byte) (string, error)
}

type UploadHandler struct {
	store Storage
	log   *slog.Logger
}

func NewUploadHandler(store Storage, log *slog.Logger) *UploadHandler {
	return &UploadHandler{store: store, log: log}
}

func (h *UploadHandler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/uploads/image", h.Image)
	mux.HandleFunc("POST /api/uploads/media", h.Media)
	mux.HandleFunc("GET /api/uploads/files/{path...}", h.ServeFile)
}

func (h *UploadHandler) ServeFile(w http.ResponseWriter, r *http.Request) {
	rawPath := r.PathValue("path")
	clean := strings.TrimLeft(path.Clean("/"+rawPath), "/")
	if clean == "" || strings.HasPrefix(clean, "..") {
		http.NotFound(w, r)
		return
	}
	fullPath := filepath.Join(storage.LocalUploadDir, filepath.FromSlash(clean))
	http.ServeFile(w, r, fullPath)
}

func (h *UploadHandler) Image(w http.ResponseWriter, r *http.Request) {
	if !h.store.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "image storage is not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(64<<10))
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "image must be 2 MB or smaller")
		return
	}

	kind := r.FormValue("kind")
	if kind != "profile" && kind != "banner" && kind != "chat" {
		writeError(w, http.StatusBadRequest, "kind must be profile, banner, or chat")
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read the image")
		return
	}
	if len(data) == 0 || len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "image must be 2 MB or smaller")
		return
	}

	contentType := http.DetectContentType(data)
	ext, ok := allowedImages[contentType]
	if !ok {
		writeError(w, http.StatusBadRequest, "image must be JPEG, PNG, GIF, or WebP")
		return
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		h.log.Error("generate file name failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	path := kind + "/" + hex.EncodeToString(raw) + ext

	url, err := h.store.Upload(r.Context(), path, contentType, data)
	if err != nil {
		h.log.Error("upload to storage failed", "error", err)
		writeError(w, http.StatusBadGateway, "could not store the image, please try again")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"url": url})
}

func (h *UploadHandler) Media(w http.ResponseWriter, r *http.Request) {
	if !h.store.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "media storage is not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBytes+(64<<10))
	if err := r.ParseMultipartForm(maxMediaBytes); err != nil {
		writeError(w, http.StatusBadRequest, "media must be 15 MB or smaller")
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "media file is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxMediaBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read the media")
		return
	}
	if len(data) == 0 || len(data) > maxMediaBytes {
		writeError(w, http.StatusBadRequest, "media must be 15 MB or smaller")
		return
	}

	contentType := http.DetectContentType(data)
	meta, ok := allowedChatMedia[contentType]
	if !ok {
		writeError(w, http.StatusBadRequest, "media must be JPEG, PNG, GIF, WebP, MP4, or WebM")
		return
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		h.log.Error("generate file name failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	path := "chat/" + hex.EncodeToString(raw) + meta.ext

	url, err := h.store.Upload(r.Context(), path, contentType, data)
	if err != nil {
		h.log.Error("upload media to storage failed", "error", err)
		writeError(w, http.StatusBadGateway, "could not store the media, please try again")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"url":       url,
		"mediaType": meta.mediaType,
	})
}