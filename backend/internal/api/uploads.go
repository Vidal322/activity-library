package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Vidal322/activity-library/internal/store"
)

const (
	uploadURLPrefix   = "/uploads/"
	uploadFormField   = "file"
	uploadSniffLen    = 512
	uploadFormMemory  = 1 << 20
	uploadFormSlack   = 64 << 10
	uploadCacheHeader = "public, max-age=31536000, immutable"
)

var uploadNamePattern = regexp.MustCompile(`^[0-9a-f]{32}\.(jpg|png|webp)$`)

var uploadTypes = map[string]struct{ ext, contentType string }{
	"image/jpeg": {".jpg", "image/jpeg"},
	"image/png":  {".png", "image/png"},
	"image/webp": {".webp", "image/webp"},
}

var uploadContentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

type uploadResponse struct {
	URL string `json:"url"`
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	limit := s.config.Upload.MaxBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+uploadFormSlack)

	if err := r.ParseMultipartForm(uploadFormMemory); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.writeUploadTooLarge(w)
			return
		}
		s.writeBadRequest(w, msgUploadMissing)
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, _, err := r.FormFile(uploadFormField)
	if err != nil {
		s.writeBadRequest(w, msgUploadMissing)
		return
	}
	defer file.Close()

	head := make([]byte, uploadSniffLen)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		s.writeInternalError(w, r, "Failed to read the upload", "error", err)
		return
	}
	head = head[:n]

	kind, ok := uploadTypes[http.DetectContentType(head)]
	if !ok {
		if err := writeErrorJSON(w, http.StatusUnsupportedMediaType, msgUploadType); err != nil {
			loggerFrom(r.Context()).Error("Failed to write upload type response", "error", err)
		}
		return
	}

	name, err := s.storeUpload(head, file, limit, kind.ext)
	if errors.Is(err, errUploadTooLarge) {
		s.writeUploadTooLarge(w)
		return
	}
	if err != nil {
		s.writeInternalError(w, r, "Failed to store the upload", "error", err)
		return
	}

	if err := writeJSON(w, http.StatusCreated, uploadResponse{URL: uploadURLPrefix + name}); err != nil {
		loggerFrom(r.Context()).Error("Failed to write upload response", "error", err)
	}
}

var errUploadTooLarge = errors.New("upload too large")

func (s *Server) storeUpload(head []byte, rest io.Reader, limit int64, ext string) (string, error) {
	if int64(len(head)) > limit {
		return "", errUploadTooLarge
	}

	if err := os.MkdirAll(s.config.Upload.Dir, 0o755); err != nil {
		return "", err
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	name := hex.EncodeToString(raw) + ext
	path := filepath.Join(s.config.Upload.Dir, name)

	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}

	remaining := limit - int64(len(head))
	_, err = out.Write(head)
	var copied int64
	if err == nil {
		copied, err = io.Copy(out, io.LimitReader(rest, remaining+1))
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil && copied > remaining {
		err = errUploadTooLarge
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}

	return name, nil
}

func (s *Server) writeUploadTooLarge(w http.ResponseWriter) {
	if err := writeErrorJSON(w, http.StatusRequestEntityTooLarge, msgUploadTooLarge); err != nil {
		s.logger.Error("Failed to write upload too large response", "error", err)
	}
}

func (s *Server) handleServeUpload(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "*")
	if !uploadNamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}

	f, err := os.Open(filepath.Join(s.config.Upload.Dir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	h := w.Header()
	h.Set("Content-Type", uploadContentTypes[filepath.Ext(name)])
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", uploadCacheHeader)
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func (s *Server) removeUploads(r *http.Request, urls []string) {
	logger := loggerFrom(r.Context())

	var removable []string
	for _, url := range urls {
		name, ok := strings.CutPrefix(url, uploadURLPrefix)
		if ok && uploadNamePattern.MatchString(name) {
			removable = append(removable, url)
		}
	}
	if len(removable) == 0 {
		return
	}

	err := store.ReleaseImages(r.Context(), s.pool, removable, func(url string) {
		name := strings.TrimPrefix(url, uploadURLPrefix)
		err := os.Remove(filepath.Join(s.config.Upload.Dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Error("Failed to remove an upload", "error", err, "name", name)
		}
	})
	if err != nil {
		logger.Error("Failed to release the uploads of a deleted game", "error", err)
	}
}

func (s *Server) handleDeleteGame(w http.ResponseWriter, r *http.Request) {
	gameID := chi.URLParam(r, "id")
	if !validUUID(gameID) {
		s.writeBadRequest(w, "malformed game id")
		return
	}

	with := r.URL.Query().Get("with_variations") == "true"

	images, err := store.DeleteGame(r.Context(), s.pool, gameID, with)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	s.removeUploads(r, images)
	w.WriteHeader(http.StatusNoContent)
}

func validUUID(id string) bool {
	var parsed pgtype.UUID
	return parsed.Scan(id) == nil
}
