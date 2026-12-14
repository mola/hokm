package httpapi

import (
	"crypto/rand"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"hokm/server/internal/httpx"
	"hokm/server/internal/store"
)

const (
	maxVoiceBytes = 512 << 10
	voiceIDLen    = 24
)

// voiceUpload stores one short clip. The table only ever relays its id, so the
// websocket stays small and a clip can be fetched once by everyone.
func (d Deps) voiceUpload(w http.ResponseWriter, r *http.Request, user *store.User) {
	if d.Hub == nil || !d.Hub.CanUploadVoice(user.ID) {
		httpx.Error(w, r, http.StatusForbidden, "voice_locked", "پیام صوتی در این اتاق مجاز نیست")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceBytes+(64<<10))
	if err := r.ParseMultipartForm(maxVoiceBytes + (64 << 10)); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_upload", "فایل خوانده نشد")
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "no_audio", "فایل صوتی نیامده")
		return
	}
	defer file.Close()

	if header.Size > maxVoiceBytes {
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "too_large", "صدا بیش از حد طولانی است")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxVoiceBytes))
	if err != nil || len(data) < 256 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_audio", "فایل صوتی معتبر نیست")
		return
	}

	ext := audioExtension(data)
	if ext == "" {
		httpx.Error(w, r, http.StatusUnsupportedMediaType, "bad_audio",
			"فقط صدای ضبط‌شده پذیرفته می‌شود")
		return
	}

	dir := d.VoiceDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "hokm-voice")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره صدا ممکن نشد")
		return
	}

	id := newVoiceID()
	if err := os.WriteFile(filepath.Join(dir, id+ext), data, 0o644); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره صدا ممکن نشد")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id":  id,
		"url": "/v1/voice/" + id,
	})
}

// voiceGet serves a stored clip.
func (d Deps) voiceGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validVoiceID(id) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "صدا پیدا نشد")
		return
	}
	dir := d.VoiceDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "hokm-voice")
	}
	for _, ext := range []string{".m4a", ".ogg", ".webm", ".mp3"} {
		path := filepath.Join(dir, id+ext)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		w.Header().Set("Content-Type", audioContentType(ext))
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, path)
		return
	}
	httpx.Error(w, r, http.StatusNotFound, "not_found", "صدا پیدا نشد")
}

// validVoiceID matches the ids newVoiceID can produce.
func validVoiceID(id string) bool {
	if len(id) != voiceIDLen {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func newVoiceID() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, voiceIDLen)
	if _, err := rand.Read(buf); err != nil {
		panic("httpapi: no entropy for a voice id: " + err.Error())
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

// audioExtension sniffs the container so only real recordings are stored.
func audioExtension(data []byte) string {
	if len(data) > 12 && string(data[4:8]) == "ftyp" {
		return ".m4a"
	}
	if len(data) > 4 && string(data[:4]) == "OggS" {
		return ".ogg"
	}
	if len(data) > 4 && data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3 {
		return ".webm"
	}
	if len(data) > 3 && string(data[:3]) == "ID3" {
		return ".mp3"
	}
	return ""
}

func audioContentType(ext string) string {
	switch ext {
	case ".ogg":
		return "audio/ogg"
	case ".webm":
		return "audio/webm"
	case ".mp3":
		return "audio/mpeg"
	default:
		return "audio/mp4"
	}
}
