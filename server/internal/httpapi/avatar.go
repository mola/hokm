package httpapi

import (
	"crypto/rand"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"hokm/server/internal/httpx"
)

const (
	maxAvatarBytes = 512 << 10
	avatarIDLen    = 12
)

// avatarUpload stores a portrait chosen from the gallery or the camera. The
// returned id is the avatar token ("u" + id), which every seat frame carries.
func (d Deps) avatarUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+(64<<10))
	if err := r.ParseMultipartForm(maxAvatarBytes + (64 << 10)); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_upload", "تصویر خوانده نشد")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "no_image", "تصویری نیامده")
		return
	}
	defer file.Close()
	if header.Size > maxAvatarBytes {
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "too_large", "تصویر بیش از حد بزرگ است")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes))
	if err != nil || len(data) < 128 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_image", "تصویر معتبر نیست")
		return
	}
	ext := imageExtension(data)
	if ext == "" {
		httpx.Error(w, r, http.StatusUnsupportedMediaType, "bad_image", "فقط JPEG یا PNG پذیرفته می‌شود")
		return
	}

	dir := d.AvatarDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "hokm-avatars")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره تصویر ممکن نشد")
		return
	}

	id := newAvatarID()
	if err := os.WriteFile(filepath.Join(dir, id+ext), data, 0o644); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره تصویر ممکن نشد")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id":     id,
		"avatar": "u" + id,
		"url":    "/v1/avatar/" + id,
	})
}

// avatarGet serves a stored portrait.
func (d Deps) avatarGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validAvatarID(id) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "تصویر پیدا نشد")
		return
	}
	dir := d.AvatarDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "hokm-avatars")
	}
	for _, ext := range []string{".jpg", ".png"} {
		path := filepath.Join(dir, id+ext)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		content := "image/png"
		if ext == ".jpg" {
			content = "image/jpeg"
		}
		w.Header().Set("Content-Type", content)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFile(w, r, path)
		return
	}
	httpx.Error(w, r, http.StatusNotFound, "not_found", "تصویر پیدا نشد")
}

func newAvatarID() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, avatarIDLen)
	if _, err := rand.Read(buf); err != nil {
		panic("httpapi: no entropy for an avatar id: " + err.Error())
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func validAvatarID(id string) bool {
	if len(id) != avatarIDLen {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// imageExtension sniffs the header so only real pictures are stored.
func imageExtension(data []byte) string {
	if len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg"
	}
	if len(data) > 8 && string(data[1:4]) == "PNG" {
		return ".png"
	}
	return ""
}
