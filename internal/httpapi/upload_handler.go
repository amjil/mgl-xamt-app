package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"xamt-server/internal/auth"
	"xamt-server/internal/config"
	"xamt-server/internal/domain"
)

const (
	maxAvatarBytes = 2 << 20
	maxMediaBytes  = 10 << 20
	minAudioBytes  = 256
	thumbMaxEdge   = 180
)

var (
	safeFilenameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	allowedImgExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
	allowedAudExts = map[string]bool{".webm": true, ".mp4": true, ".mp3": true, ".ogg": true, ".wav": true}
	audioExtAlias  = map[string]string{".m4a": ".mp4", ".aac": ".mp4", ".3gp": ".mp4"}
)

type UploadHandler struct {
	cfg    *config.Config
	pool   *pgxpool.Pool
	tokens *auth.TokenStore
}

func NewUploadHandler(cfg *config.Config, pool *pgxpool.Pool, tokens *auth.TokenStore) *UploadHandler {
	_ = os.MkdirAll(cfg.StorageDir, 0o755)
	return &UploadHandler{cfg: cfg, pool: pool, tokens: tokens}
}

// POST /api/v1/uploads
func (h *UploadHandler) Create(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)

	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", nil)
		return
	}

	kind := r.FormValue("kind")
	file, header, err := r.FormFile("file")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "missing_file_or_invalid_kind", nil)
		return
	}
	defer file.Close()

	switch kind {
	case "avatar":
		ext := strings.ToLower(filepath.Ext(header.Filename))
		if !allowedImgExts[ext] {
			WriteError(w, http.StatusUnprocessableEntity, "unsupported_file_type", nil)
			return
		}
		filename := uuid.NewString() + ext
		if err := h.saveBounded(file, filename, 1, maxAvatarBytes); err != nil {
			WriteError(w, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		WriteOK(w, http.StatusCreated, map[string]string{"url": "/uploads/" + filename})

	case "gallery":
		serverID, ok := h.requireSendInServer(w, r, sess.User.ID)
		if !ok {
			return
		}
		ext := strings.ToLower(filepath.Ext(header.Filename))
		if !allowedImgExts[ext] {
			WriteError(w, http.StatusUnprocessableEntity, "unsupported_file_type", nil)
			return
		}
		id := uuid.NewString()
		origName := id + ext
		if err := h.saveBounded(file, origName, 1, maxMediaBytes); err != nil {
			WriteError(w, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}

		thumbName := h.maybeCreateThumbnail(origName, id, ext)
		if thumbName == "" {
			thumbName = origName
		}

		names := []string{origName}
		if thumbName != origName {
			names = append(names, thumbName)
		}
		if err := h.grantServerFiles(r.Context(), names, serverID, sess.User.ID); err != nil {
			for _, n := range names {
				_ = os.Remove(filepath.Join(h.cfg.StorageDir, n))
			}
			WriteError(w, http.StatusInternalServerError, "grant_failed", nil)
			return
		}

		WriteOK(w, http.StatusCreated, map[string]string{
			"original": "/uploads/" + origName,
			"thumb":    "/uploads/" + thumbName,
		})

	case "audio":
		serverID, ok := h.requireSendInServer(w, r, sess.User.ID)
		if !ok {
			return
		}
		ext := resolveAudioExt(header.Filename, header.Header.Get("Content-Type"))
		if ext == "" {
			WriteError(w, http.StatusUnprocessableEntity, "unsupported_file_type", nil)
			return
		}
		filename := uuid.NewString() + ext
		if err := h.saveBounded(file, filename, minAudioBytes, maxMediaBytes); err != nil {
			WriteError(w, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		if err := h.grantServerFiles(r.Context(), []string{filename}, serverID, sess.User.ID); err != nil {
			_ = os.Remove(filepath.Join(h.cfg.StorageDir, filename))
			WriteError(w, http.StatusInternalServerError, "grant_failed", nil)
			return
		}
		WriteOK(w, http.StatusCreated, map[string]string{"url": "/uploads/" + filename})

	default:
		WriteError(w, http.StatusBadRequest, "missing_file_or_invalid_kind", nil)
	}
}

// GET /uploads/{filename}
func (h *UploadHandler) Serve(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if !safeFilenameRe.MatchString(filename) || strings.Contains(filename, "..") {
		http.NotFound(w, r)
		return
	}

	// Check whether this file is scoped to a server in upload_grants
	var serverID string
	err := h.pool.QueryRow(
		r.Context(),
		`SELECT server_id FROM upload_grants WHERE filename = $1 LIMIT 1`,
		filename,
	).Scan(&serverID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if serverID != "" {
		userID := h.authenticateDownload(r, filename)
		if userID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var member bool
		_ = h.pool.QueryRow(
			r.Context(),
			`SELECT EXISTS(SELECT 1 FROM server_members WHERE server_id = $1 AND user_id = $2)`,
			serverID, userID,
		).Scan(&member)
		if !member {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=86400")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=604800")
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	fullPath := filepath.Join(h.cfg.StorageDir, filepath.Base(filename))
	http.ServeFile(w, r, fullPath)
}

func (h *UploadHandler) authenticateDownload(r *http.Request, filename string) string {
	// 1. Bearer token (native clients / fetch)
	if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
		raw := strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
		if sess, err := h.tokens.VerifyAPIToken(r.Context(), raw); err == nil {
			return sess.User.ID
		}
	}

	// 2. Signed query URL for browser <img>/<audio>: ?uid=<uuid>&exp=<unix>&sig=<hex>
	q := r.URL.Query()
	uid, expStr, sig := q.Get("uid"), q.Get("exp"), q.Get("sig")
	if uid == "" || expStr == "" || sig == "" || h.cfg.SecretKeyBase == "" {
		return ""
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || expUnix < time.Now().Unix() {
		return ""
	}
	if _, err := uuid.Parse(uid); err != nil {
		return ""
	}

	mac := hmac.New(sha256.New, []byte(h.cfg.SecretKeyBase))
	mac.Write([]byte(fmt.Sprintf("upload:%s:%s:%s", filename, uid, expStr)))
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return ""
	}
	return uid
}

func (h *UploadHandler) requireSendInServer(w http.ResponseWriter, r *http.Request, userID string) (string, bool) {
	serverID, ok := ParseUUID(r.FormValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return "", false
	}
	var mask int32
	err := h.pool.QueryRow(
		r.Context(),
		`SELECT permissions FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, userID,
	).Scan(&mask)
	if err != nil || !domain.HasPermission(mask, domain.PermSendMessages) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return "", false
	}
	return serverID, true
}

func (h *UploadHandler) saveBounded(src io.Reader, filename string, minBytes, maxBytes int64) error {
	dstPath := filepath.Join(h.cfg.StorageDir, filename)
	dst, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("storage_error")
	}

	n, copyErr := io.Copy(dst, io.LimitReader(src, maxBytes+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dstPath)
		return fmt.Errorf("storage_error")
	}
	if n < minBytes {
		_ = os.Remove(dstPath)
		return fmt.Errorf("file_too_small")
	}
	if n > maxBytes {
		_ = os.Remove(dstPath)
		return fmt.Errorf("file_too_large")
	}
	return nil
}

func (h *UploadHandler) maybeCreateThumbnail(origName, id, ext string) string {
	f, err := os.Open(filepath.Join(h.cfg.StorageDir, origName))
	if err != nil {
		return ""
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return ""
	}

	b := src.Bounds()
	w, hPx := b.Dx(), b.Dy()
	if w <= thumbMaxEdge && hPx <= thumbMaxEdge {
		return origName
	}

	var tw, th int
	if w >= hPx {
		tw = thumbMaxEdge
		th = max(1, hPx*thumbMaxEdge/w)
	} else {
		th = thumbMaxEdge
		tw = max(1, w*thumbMaxEdge/hPx)
	}

	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	thumbExt := ".jpg"
	if ext == ".png" {
		thumbExt = ".png"
	}
	thumbName := "thumb_" + id + thumbExt
	out, err := os.Create(filepath.Join(h.cfg.StorageDir, thumbName))
	if err != nil {
		return ""
	}
	defer out.Close()

	if thumbExt == ".png" {
		if err := png.Encode(out, dst); err != nil {
			_ = os.Remove(filepath.Join(h.cfg.StorageDir, thumbName))
			return ""
		}
	} else {
		if err := jpeg.Encode(out, dst, &jpeg.Options{Quality: 82}); err != nil {
			_ = os.Remove(filepath.Join(h.cfg.StorageDir, thumbName))
			return ""
		}
	}
	return thumbName
}

func (h *UploadHandler) grantServerFiles(ctx context.Context, names []string, serverID, userID string) error {
	now := time.Now().UTC()
	for _, name := range names {
		_, err := h.pool.Exec(ctx, `
			INSERT INTO upload_grants (id, filename, server_id, user_id, inserted_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5)
			ON CONFLICT (filename) DO NOTHING
		`, uuid.NewString(), name, serverID, userID, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func resolveAudioExt(filename, mime string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if alias, ok := audioExtAlias[ext]; ok {
		return alias
	}
	if allowedAudExts[ext] {
		return ext
	}
	mime = strings.ToLower(mime)
	switch {
	case strings.Contains(mime, "wav"):
		return ".wav"
	case strings.Contains(mime, "webm"):
		return ".webm"
	case strings.Contains(mime, "ogg"):
		return ".ogg"
	case strings.Contains(mime, "mpeg"), strings.Contains(mime, "mp3"):
		return ".mp3"
	case strings.Contains(mime, "mp4"), strings.Contains(mime, "aac"):
		return ".mp4"
	default:
		return ""
	}
}
