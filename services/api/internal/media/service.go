// Layanan media: reservasi kuota (atomik), validasi berkas, konfirmasi,
// penyapu objek tak tervalidasi. Storage dipisah (Storage) agar unit test
// dapat memakai LocalStorage di direktori sementara.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// Batas ukuran upload (sebelum olahan; olahan video §2B.3 adalah pipeline
// worker — lihat docs, bukan sprint ini).
const (
	MaxImageBytes = 10 << 20  // 10 MB
	MaxVideoBytes = 100 << 20 // 100 MB sumber (hasil olahan maks 25 MB)
	MaxAudioBytes = 10 << 20  // 10 MB
	// ReservationTTL: reservasi kuota kedaluwarsa; objek staging yang tidak
	// dikonfirmasi disapu setelah ini (syarat Rizky v2 §4: <=24 jam).
	ReservationTTL = 24 * time.Hour
	// PresignTTL: URL upload presigned berlaku 10 menit (Rizky v2 §4).
	PresignTTL = 10 * time.Minute
)

// KindMedia adalah jenis aset yang dikenal kuota.
type Kind string

const (
	KindImage Kind = "image"
	KindVideo Kind = "video"
	KindAudio Kind = "audio"
)

// allowedTypes memetakan content-type yang diterima ke ekstensi kunci final
// dan batas ukuran. SVG DITOLAK (permukaan XSS via SVG — Rizky v2 §4);
// format lain yang tidak ada di sini ditolak di reservasi.
var allowedTypes = map[string]struct {
	kind Kind
	ext  string
	max  int64
}{
	"image/png":       {KindImage, "png", MaxImageBytes},
	"image/jpeg":      {KindImage, "jpg", MaxImageBytes},
	"image/webp":      {KindImage, "webp", MaxImageBytes},
	"image/gif":       {KindImage, "gif", MaxImageBytes},
	"video/mp4":       {KindVideo, "mp4", MaxVideoBytes},
	"video/webm":      {KindVideo, "webm", MaxVideoBytes},
	"video/quicktime": {KindVideo, "mov", MaxVideoBytes},
	"audio/mpeg":      {KindAudio, "mp3", MaxAudioBytes},
	"audio/mp4":       {KindAudio, "m4a", MaxAudioBytes},
	"audio/ogg":       {KindAudio, "ogg", MaxAudioBytes},
}

// SniffContentType menentukan tipe berkas dari magic bytes (bukan dari nama
// file / header Content-Type klien). Mengembalikan "" bila tidak dikenali.
func SniffContentType(head []byte) string {
	if len(head) < 12 {
		return ""
	}
	switch {
	case bytes.Equal(head[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return "image/png"
	case bytes.Equal(head[:3], []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.Equal(head[:6], []byte("GIF87a")) || bytes.Equal(head[:6], []byte("GIF89a")):
		return "image/gif"
	case bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return "image/webp"
	case bytes.Equal(head[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "video/webm"
	case len(head) >= 8 && bytes.Equal(head[4:8], []byte("ftyp")):
		// MP4 vs MOV dibedakan brand ftyp.
		if string(head[8:12]) == "qt  " {
			return "video/quicktime"
		}
		return "video/mp4"
	}
	// Audio: ID3 atau frame sync MPEG.
	if bytes.Equal(head[:3], []byte("ID3")) || (head[0] == 0xFF && head[1]&0xE0 == 0xE0) {
		return "audio/mpeg"
	}
	return ""
}

// Limits adalah kuota/fitur per paket (dibaca dari packages.limits).
type Limits struct {
	GalleryAssets   *int64 // nil = tanpa batas wajar
	VideoAssets     *int64 // nil = 0 (fail-closed)
	Invitations     *int64 // nil = 1
	ActiveMonths    *int64 // nil = selamanya
	WABlastQuota    *int64
	EGift           bool
	QRCheckin       bool
	DualLanguage    bool
	LiveStreamEmbed bool
	CustomDomain    bool
	SupportPriority bool
}

// ParseLimits membaca kuota dari jsonb limits paket.
func ParseLimits(raw []byte) Limits {
	var m map[string]any
	lim := Limits{}
	if err := json.Unmarshal(raw, &m); err != nil {
		// JSON rusak -> fail-closed: video 0, sisanya default aman.
		zero := int64(0)
		lim.VideoAssets = &zero
		return lim
	}
	intPtr := func(key string) *int64 {
		if v, ok := m[key]; ok {
			if f, ok := v.(float64); ok {
				n := int64(f)
				return &n
			}
		}
		return nil
	}
	lim.GalleryAssets = intPtr("gallery_assets")
	lim.Invitations = intPtr("invitations")
	lim.ActiveMonths = intPtr("active_months")
	lim.WABlastQuota = intPtr("wa_blast_quota")
	// Kunci kanonik video_assets (00007); fallback gallery_videos (seed 00005).
	if v := intPtr("video_assets"); v != nil {
		lim.VideoAssets = v
	} else if v := intPtr("gallery_videos"); v != nil {
		lim.VideoAssets = v
	}
	if lim.VideoAssets == nil {
		zero := int64(0)
		lim.VideoAssets = &zero
	}
	boolVal := func(key string) bool {
		if v, ok := m[key]; ok {
			if b, ok := v.(bool); ok {
				return b
			}
		}
		return false
	}
	lim.EGift = boolVal("e_gift")
	lim.QRCheckin = boolVal("qr_checkin")
	lim.DualLanguage = boolVal("dual_language")
	lim.LiveStreamEmbed = boolVal("live_stream_embed")
	lim.CustomDomain = boolVal("custom_domain")
	lim.SupportPriority = boolVal("support_priority")
	return lim
}

// Service adalah layanan media (reservasi + konfirmasi + sapu).
type Service struct {
	Pool    *pgxpool.Pool
	Storage Storage
	Logger  *slog.Logger
}

func NewService(pool *pgxpool.Pool, storage Storage, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{Pool: pool, Storage: storage, Logger: logger}
}

// ReserveInput adalah permintaan reservasi upload.
type ReserveInput struct {
	OwnerID      uuid.UUID
	InvitationID uuid.UUID
	ContentType  string
	SizeBytes    int64
}

// ReserveOutput adalah hasil reservasi.
type ReserveOutput struct {
	AssetID       uuid.UUID         `json:"asset_id"`
	StorageKey    string            `json:"storage_key"`
	UploadURL     string            `json:"upload_url"`
	UploadMethod  string            `json:"upload_method"` // "put" (R2 presigned) | "multipart" (local dev)
	UploadHeaders map[string]string `json:"upload_headers,omitempty"`
	ExpiresAt     time.Time         `json:"expires_at"`
}

// Reserve memeriksa kuota paket (atomik dalam transaksi) lalu menerbitkan
// URL upload. Kuota dihitung dari aset berstatus reserved/validating/ready.
func (s *Service) Reserve(ctx context.Context, in ReserveInput) (*ReserveOutput, error) {
	ct, _, _ := strings.Cut(in.ContentType, ";")
	ct = strings.ToLower(strings.TrimSpace(ct))
	spec, ok := allowedTypes[ct]
	if !ok {
		return nil, fmt.Errorf("tipe berkas %q tidak diterima (terima: png/jpg/webp/gif, mp4/webm/mov, mp3/m4a/ogg; SVG ditolak)", ct)
	}
	if in.SizeBytes <= 0 || in.SizeBytes > spec.max {
		return nil, fmt.Errorf("ukuran %d byte di luar batas %s (%d byte)", in.SizeBytes, ct, spec.max)
	}
	// Kunci staging dibuat server; kunci final deterministik dari asset id.
	assetID := uuid.New()
	stagingKey := "staging/" + assetID.String()
	finalKey := "media/" + assetID.String() + "." + spec.ext
	expires := time.Now().Add(ReservationTTL)

	err := db.WithTenantTx(ctx, s.Pool, in.OwnerID, func(q *sqlc.Queries) error {
		inv, err := q.GetInvitationByID(ctx, in.InvitationID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("undangan tidak ditemukan")
			}
			return err
		}
		if inv.OwnerID != in.OwnerID {
			return fmt.Errorf("undangan tidak ditemukan")
		}
		if inv.PackageID.Valid {
			pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
			if err != nil {
				return err
			}
			lim := ParseLimits(pkg.Limits)
			var quota *int64
			switch spec.kind {
			case KindImage:
				quota = lim.GalleryAssets
			case KindVideo:
				quota = lim.VideoAssets
			case KindAudio:
				// Audio (musik) tidak dihitung ke kuota galeri/video.
				quota = nil
			}
			if quota != nil {
				used, err := q.CountMediaByInvitationKind(ctx, sqlc.CountMediaByInvitationKindParams{
					InvitationID: pgtype.UUID{Bytes: in.InvitationID, Valid: true}, Kind: string(spec.kind),
				})
				if err != nil {
					return err
				}
				if used >= *quota {
					return fmt.Errorf("kuota %s paket tercapai (%d)", spec.kind, *quota)
				}
			}
		}
		if _, err := q.CreateMediaAsset(ctx, sqlc.CreateMediaAssetParams{
			ID:                   assetID,
			OwnerID:              in.OwnerID,
			InvitationID:         pgtype.UUID{Bytes: in.InvitationID, Valid: true},
			StorageKey:           finalKey,
			Kind:                 string(spec.kind),
			ContentType:          ct,
			SizeBytes:            in.SizeBytes,
			ReservationExpiresAt: timePtr(expires),
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// URL upload: presigned PUT (R2) atau endpoint multipart lokal.
	uploadURL, headers, err := s.Storage.PresignPut(ctx, stagingKey, ct, in.SizeBytes, PresignTTL)
	if err != nil {
		return nil, fmt.Errorf("buat URL upload: %w", err)
	}
	method := "put"
	if uploadURL == "" {
		// LocalStorage: upload via API.
		method = "multipart"
		uploadURL = "/v1/media/" + assetID.String() + "/upload"
	}
	return &ReserveOutput{
		AssetID:       assetID,
		StorageKey:    finalKey,
		UploadURL:     uploadURL,
		UploadMethod:  method,
		UploadHeaders: headers,
		ExpiresAt:     expires,
	}, nil
}

// UploadLocal menerima upload multipart langsung (hanya driver local).
// Memvalidasi magic bytes + ukuran sebelum menyimpan ke staging.
func (s *Service) UploadLocal(ctx context.Context, ownerID, assetID uuid.UUID, r io.Reader) (int64, string, error) {
	asset, err := s.getOwnedAsset(ctx, ownerID, assetID)
	if err != nil {
		return 0, "", err
	}
	if asset.Status != "reserved" {
		return 0, "", fmt.Errorf("aset sudah %s, tidak bisa diunggah ulang", asset.Status)
	}
	spec, ok := allowedTypes[asset.ContentType]
	if !ok {
		return 0, "", fmt.Errorf("tipe aset %q tidak dikenal", asset.ContentType)
	}
	limited := io.LimitReader(r, spec.max+1)
	buf := make([]byte, 4096)
	n, err := io.ReadFull(limited, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return 0, "", err
	}
	head := buf[:n]
	sniffed := SniffContentType(padHead(head))
	if sniffed == "" {
		return 0, "", fmt.Errorf("berkas tidak dikenali (magic bytes tidak valid)")
	}
	if sniffed != asset.ContentType {
		return 0, "", fmt.Errorf("tipe berkas %s tidak cocok dengan deklarasi %s", sniffed, asset.ContentType)
	}
	stagingKey := "staging/" + assetID.String()
	combined := io.MultiReader(bytes.NewReader(head), limited)
	if err := s.Storage.Put(ctx, stagingKey, combined, sniffed); err != nil {
		return 0, "", err
	}
	size, _, err := s.Storage.Head(ctx, stagingKey)
	if err != nil {
		return 0, "", err
	}
	if size > spec.max {
		_ = s.Storage.Delete(ctx, stagingKey)
		return 0, "", fmt.Errorf("ukuran %d byte melebihi batas %s (%d byte)", size, asset.ContentType, spec.max)
	}
	return size, sniffed, nil
}

func padHead(b []byte) []byte {
	if len(b) >= 12 {
		return b
	}
	out := make([]byte, 12)
	copy(out, b)
	return out
}

// Confirm memvalidasi objek staging (magic bytes + ukuran nyata) lalu
// memindahkan ke kunci final dan menandai aset ready. Idempoten: aset ready
// yang dikonfirmasi ulang mengembalikan sukses tanpa perubahan.
func (s *Service) Confirm(ctx context.Context, ownerID, assetID uuid.UUID) (*sqlc.MediaAsset, error) {
	asset, err := s.getOwnedAsset(ctx, ownerID, assetID)
	if err != nil {
		return nil, err
	}
	if asset.Status == "ready" {
		return asset, nil
	}
	if asset.Status != "reserved" && asset.Status != "validating" {
		return nil, fmt.Errorf("aset berstatus %s, tidak bisa dikonfirmasi", asset.Status)
	}
	if asset.ReservationExpiresAt != nil && time.Now().After(*asset.ReservationExpiresAt) {
		return nil, fmt.Errorf("reservasi kedaluwarsa — buat reservasi baru")
	}
	stagingKey := "staging/" + assetID.String()
	size, _, err := s.Storage.Head(ctx, stagingKey)
	if err != nil {
		return nil, fmt.Errorf("objek staging tidak ditemukan (upload belum selesai?): %w", err)
	}
	if size <= 0 {
		return nil, fmt.Errorf("objek staging kosong")
	}
	// Validasi magic bytes dari 4 KiB pertama objek staging.
	rc, _, err := s.Storage.Get(ctx, stagingKey)
	if err != nil {
		return nil, fmt.Errorf("baca staging: %w", err)
	}
	head := make([]byte, 4096)
	n, _ := io.ReadFull(rc, head)
	_ = rc.Close()
	sniffed := SniffContentType(padHead(head[:n]))
	if sniffed == "" {
		return nil, fmt.Errorf("berkas staging tidak dikenali (magic bytes tidak valid)")
	}
	if sniffed != asset.ContentType {
		return nil, fmt.Errorf("tipe berkas staging %s tidak cocok dengan deklarasi %s", sniffed, asset.ContentType)
	}
	if err := s.Storage.Copy(ctx, stagingKey, asset.StorageKey); err != nil {
		return nil, fmt.Errorf("pindah ke kunci final: %w", err)
	}
	if err := s.Storage.Delete(ctx, stagingKey); err != nil {
		s.Logger.WarnContext(ctx, "gagal hapus staging setelah confirm", slog.String("key", stagingKey), slog.Any("error", err))
	}
	var updated *sqlc.MediaAsset
	err = db.WithTenantTx(ctx, s.Pool, ownerID, func(q *sqlc.Queries) error {
		n, err := q.ConfirmMediaAsset(ctx, sqlc.ConfirmMediaAssetParams{
			ID: assetID, OwnerID: ownerID, SizeBytes: size, ContentType: sniffed,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("aset tidak dapat dikonfirmasi (status berubah?)")
		}
		a, err := q.GetMediaAssetByID(ctx, assetID)
		if err != nil {
			return err
		}
		updated = &a
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) getOwnedAsset(ctx context.Context, ownerID, assetID uuid.UUID) (*sqlc.MediaAsset, error) {
	var asset *sqlc.MediaAsset
	err := db.WithTenantRead(ctx, s.Pool, ownerID, func(q *sqlc.Queries) error {
		a, err := q.GetMediaAssetByID(ctx, assetID)
		if err != nil {
			return err
		}
		if a.OwnerID != ownerID {
			return fmt.Errorf("aset tidak ditemukan")
		}
		asset = &a
		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("aset tidak ditemukan")
		}
		return nil, err
	}
	return asset, nil
}

// SweepOrphaned menghapus objek staging + menandai orphaned untuk reservasi
// yang kedaluwarsa. Dipanggil job media_sweep (River, pool worker).
// Pool Service HARUS pool saas_worker (kebijakan media_assets_system_worker,
// migrasi 00010) — dengan pool api, RLS menolak daftar reservasi.
func (s *Service) SweepOrphaned(ctx context.Context) (int, error) {
	q := sqlc.New(s.Pool)
	expired, err := q.ListExpiredReservations(ctx, 100)
	if err != nil {
		return 0, fmt.Errorf("daftar reservasi kedaluwarsa: %w", err)
	}
	swept := 0
	for _, a := range expired {
		if err := s.Storage.Delete(ctx, "staging/"+a.ID.String()); err != nil {
			s.Logger.WarnContext(ctx, "sweep: gagal hapus staging", slog.String("asset", a.ID.String()), slog.Any("error", err))
		}
		n, err := q.MarkMediaOrphaned(ctx, a.ID)
		if err != nil {
			s.Logger.WarnContext(ctx, "sweep: gagal tandai orphaned", slog.String("asset", a.ID.String()), slog.Any("error", err))
			continue
		}
		swept += int(n)
	}
	return swept, nil
}

// StagingKeyFor mengembalikan kunci staging untuk satu asset id.
func StagingKeyFor(assetID uuid.UUID) string { return "staging/" + assetID.String() }

func timePtr(t time.Time) *time.Time { return &t }
