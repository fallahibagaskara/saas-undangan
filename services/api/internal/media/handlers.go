// Factory storage dari config + handler HTTP media (huma v2).
package media

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
)

// NewStorageFromConfig membangun Storage dari config.
// local = disk (dev); r2 = Cloudflare R2 (production). Kredensial R2 hanya
// lewat env; driver r2 tanpa kredensial = fail-closed (error saat start).
func NewStorageFromConfig(cfg config.Config) (Storage, error) {
	switch cfg.StorageDriver {
	case "", "local":
		dir := cfg.StorageLocalDir
		if dir == "" {
			dir = "./data/storage"
		}
		return NewLocalStorage(dir, cfg.PublicBaseURL), nil
	case "r2":
		if cfg.R2AccountID == "" || cfg.R2AccessKeyID == "" || cfg.R2SecretAccessKey == "" || cfg.R2Bucket == "" {
			return nil, fmt.Errorf("STORAGE_DRIVER=r2 butuh R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, R2_BUCKET")
		}
		endpoint := "https://" + cfg.R2AccountID + ".r2.cloudflarestorage.com"
		return NewS3Storage(endpoint, cfg.R2Bucket, cfg.R2AccessKeyID, cfg.R2SecretAccessKey, "auto", cfg.R2PublicBase), nil
	default:
		return nil, fmt.Errorf("STORAGE_DRIVER tidak dikenal: %q (local|r2)", cfg.StorageDriver)
	}
}

// ---------- Handler HTTP ----------

type Handlers struct {
	Svc    *Service
	Logger *slog.Logger
}

func (h *Handlers) log() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return slog.Default()
}

func (h *Handlers) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "media-reserve", Method: http.MethodPost, Path: "/v1/media",
		Summary: "Reservasi upload media (kuota paket ditegakkan; mengembalikan URL upload)",
		Tags:    []string{"media"},
	}, h.reserve)
	huma.Register(api, huma.Operation{
		OperationID: "media-confirm", Method: http.MethodPost, Path: "/v1/media/{id}/confirm",
		Summary: "Konfirmasi upload (validasi magic bytes + pindah ke kunci final)",
		Tags:    []string{"media"},
	}, h.confirm)
}

type reserveInput struct {
	Body struct {
		InvitationID uuid.UUID `json:"invitation_id"`
		ContentType  string    `json:"content_type" maxLength:"100"`
		SizeBytes    int64     `json:"size_bytes" minimum:"1"`
	}
}

type reserveOutput struct {
	Body ReserveOutput
}

func (h *Handlers) reserve(ctx context.Context, in *reserveInput) (*reserveOutput, error) {
	info, ok := auth.InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("login diperlukan")
	}
	out, err := h.Svc.Reserve(ctx, ReserveInput{
		OwnerID:      info.UserID,
		InvitationID: in.Body.InvitationID,
		ContentType:  in.Body.ContentType,
		SizeBytes:    in.Body.SizeBytes,
	})
	if err != nil {
		if strings.Contains(err.Error(), "kuota") {
			return nil, huma.Error403Forbidden(err.Error())
		}
		if strings.Contains(err.Error(), "tidak ditemukan") {
			return nil, huma.Error404NotFound(err.Error())
		}
		if strings.Contains(err.Error(), "tidak diterima") || strings.Contains(err.Error(), "di luar batas") {
			return nil, huma.Error400BadRequest(err.Error())
		}
		return nil, err
	}
	return &reserveOutput{Body: *out}, nil
}

type confirmInput struct {
	ID uuid.UUID `path:"id"`
}

type confirmOutput struct {
	Body struct {
		AssetID     uuid.UUID `json:"asset_id"`
		StorageKey  string    `json:"storage_key"`
		Status      string    `json:"status"`
		SizeBytes   int64     `json:"size_bytes"`
		ContentType string    `json:"content_type"`
	}
}

func (h *Handlers) confirm(ctx context.Context, in *confirmInput) (*confirmOutput, error) {
	info, ok := auth.InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("login diperlukan")
	}
	asset, err := h.Svc.Confirm(ctx, info.UserID, in.ID)
	if err != nil {
		if strings.Contains(err.Error(), "tidak ditemukan") {
			return nil, huma.Error404NotFound(err.Error())
		}
		return nil, huma.Error400BadRequest(err.Error())
	}
	var out confirmOutput
	out.Body.AssetID = asset.ID
	out.Body.StorageKey = asset.StorageKey
	out.Body.Status = asset.Status
	out.Body.SizeBytes = asset.SizeBytes
	out.Body.ContentType = asset.ContentType
	return &out, nil
}

// UploadLocalHandler adalah endpoint multipart untuk driver local
// (POST /v1/media/{id}/upload). Didaftarkan langsung di chi (bukan huma)
// karena body-nya multipart, bukan JSON. R2 tidak memakai endpoint ini
// (upload langsung presigned PUT).
func (h *Handlers) UploadLocalHandler(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.InfoFrom(r.Context())
	if !ok {
		http.Error(w, `{"error":"login diperlukan"}`, http.StatusUnauthorized)
		return
	}
	idStr := chi.URLParam(r, "id")
	assetID, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"id aset tidak valid"}`, http.StatusBadRequest)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, `{"error":"form multipart tidak valid"}`, http.StatusBadRequest)
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, `{"error":"field file wajib diisi"}`, http.StatusBadRequest)
		return
	}
	defer func() { _ = f.Close() }()
	size, ct, err := h.Svc.UploadLocal(r.Context(), info.UserID, assetID, f)
	if err != nil {
		h.log().WarnContext(r.Context(), "upload lokal gagal", slog.Any("error", err))
		http.Error(w, `{"error":"`+escapeJSON(err.Error())+`"}`, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"asset_id":%q,"size_bytes":%d,"content_type":%q}`, assetID.String(), size, ct)
}

func escapeJSON(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ")
	return r.Replace(s)
}

// ServeMediaHandler menyajikan satu objek storage untuk halaman publik
// (GET /media/{key...}). Hanya untuk kunci final (media/..., og, snapshot
// tidak lewat sini — snapshot disajikan penyaji publik). Kunci staging
// tidak pernah disajikan.
func ServeMediaHandler(storage Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/media/")
		if key == "" || strings.HasPrefix(key, "staging/") || strings.Contains(key, "..") {
			http.NotFound(w, r)
			return
		}
		rc, ct, err := storage.Get(r.Context(), key)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = rc.Close() }()
		if ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		// Aset media publik (foto/galeri) boleh di-cache edge 1 hari; objek
		// memakai kunci berversi/acak sehingga tidak ada risiko basi.
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = io.Copy(w, rc)
	}
}
