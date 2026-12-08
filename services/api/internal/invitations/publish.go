package invitations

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

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// ---------- Snapshot ----------

// BuildSnapshot merakit snapshot publish dari data + sections + tema.
// Dipakai publish, pratinjau editor, dan fallback render saat penyajian.
func (s *Service) BuildSnapshot(ctx context.Context, userID, id uuid.UUID) (*render.Snapshot, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return s.buildSnapshotFromRows(ctx, inv)
}

// buildSnapshotFromRows merakit snapshot dari baris invitations (tanpa cek
// kepemilikan — pemanggil sudah memastikan otorisasi).
func (s *Service) buildSnapshotFromRows(ctx context.Context, inv sqlc.Invitation) (*render.Snapshot, error) {
	var dataRaw []byte
	var sections []sqlc.InvitationSection
	err := db.WithTenantRead(ctx, s.Pool, inv.OwnerID, func(q *sqlc.Queries) error {
		d, err := q.GetInvitationData(ctx, inv.ID)
		if err != nil {
			if err == pgx.ErrNoRows {
				dataRaw = []byte("{}")
			} else {
				return err
			}
		} else {
			dataRaw = d.Data
		}
		rows, err := q.ListSectionsByInvitation(ctx, inv.ID)
		if err != nil {
			return err
		}
		sections = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.assembleSnapshot(ctx, inv, dataRaw, sections)
}

// assembleSnapshot mengubah baris DB menjadi Snapshot siap render.
func (s *Service) assembleSnapshot(ctx context.Context, inv sqlc.Invitation, dataRaw []byte, sections []sqlc.InvitationSection) (*render.Snapshot, error) {
	data, err := render.ParseInvitationData(dataRaw)
	if err != nil {
		return nil, err
	}
	if err := validate.ValidateInvitationData(dataRaw); err != nil {
		return nil, fmt.Errorf("data undangan tidak valid: %w", err)
	}
	themeSlug := data.ThemeSlug
	if themeSlug == "" {
		themeSlug = "arunika"
	}
	var theme sqlc.Theme
	err = db.WithTenantRead(ctx, s.Pool, inv.OwnerID, func(q *sqlc.Queries) error {
		t, err := q.GetThemeBySlug(ctx, themeSlug)
		if err != nil {
			return err
		}
		theme = t
		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("tema %q tidak ditemukan", themeSlug)
		}
		return nil, err
	}
	tok, err := validate.ParseDesignToken(theme.Tokens)
	if err != nil {
		return nil, fmt.Errorf("token tema %q tidak valid: %w", themeSlug, err)
	}
	secs := make([]render.Section, 0, len(sections))
	assetIDs := map[string]bool{}
	for _, sec := range sections {
		cfg := map[string]any{}
		if len(sec.Config) > 0 {
			if err := json.Unmarshal(sec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("config section %s bukan JSON: %w", sec.Type, err)
			}
		}
		if err := validate.ValidateSection(sec.Type, sec.Config); err != nil {
			return nil, fmt.Errorf("section %s tidak valid: %w", sec.Type, err)
		}
		secs = append(secs, render.Section{
			Type: sec.Type, Variant: sec.Variant, Enabled: sec.IsEnabled, Config: cfg,
		})
		collectAssetIDs(cfg, assetIDs)
	}
	assets := map[string]render.AssetView{}
	if len(assetIDs) > 0 {
		ids := make([]uuid.UUID, 0, len(assetIDs))
		for id := range assetIDs {
			u, err := uuid.Parse(id)
			if err != nil {
				return nil, fmt.Errorf("asset id tidak valid: %q", id)
			}
			ids = append(ids, u)
		}
		var rows []sqlc.MediaAsset
		err := db.WithTenantRead(ctx, s.Pool, inv.OwnerID, func(q *sqlc.Queries) error {
			r, err := q.ListMediaAssetsByIDs(ctx, ids)
			if err != nil {
				return err
			}
			rows = r
			return nil
		})
		if err != nil {
			return nil, err
		}
		for _, a := range rows {
			// Hanya aset ready milik undangan ini yang masuk snapshot; aset
			// lain diabaikan diam-diam (section fallback ke ornamen).
			if a.Status != "ready" || !a.InvitationID.Valid || a.InvitationID.Bytes != inv.ID {
				continue
			}
			assets[a.ID.String()] = render.AssetView{
				StorageKey: a.StorageKey, Kind: a.Kind, ContentType: a.ContentType,
			}
		}
	}
	return &render.Snapshot{
		InvitationID: inv.ID,
		Slug:         inv.Slug,
		Version:      int(inv.CurrentVersion),
		Title:        inv.Title,
		ThemeSlug:    themeSlug,
		Token:        tok,
		Data:         data,
		Sections:     secs,
		Assets:       assets,
		Lang:         "id",
		BaseURL:      s.BaseURL,
	}, nil
}

// collectAssetIDs mengumpulkan UUID aset yang dirujuk satu config section.
func collectAssetIDs(cfg map[string]any, out map[string]bool) {
	keys := []string{"bgAssetId", "videoAssetId", "bridePhotoAssetId", "groomPhotoAssetId", "assetId", "posterAssetId"}
	for _, k := range keys {
		if v, ok := cfg[k].(string); ok && v != "" {
			out[v] = true
		}
	}
	if ids, ok := cfg["assetIds"].([]any); ok {
		for _, v := range ids {
			if id, ok := v.(string); ok && id != "" {
				out[id] = true
			}
		}
	}
	if items, ok := cfg["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if id, ok := m["assetId"].(string); ok && id != "" {
					out[id] = true
				}
			}
		}
	}
	// Block bebas Fase B: aset elemen gambar hidup di elements[].assetId.
	if els, ok := cfg["elements"].([]any); ok {
		for _, it := range els {
			if m, ok := it.(map[string]any); ok {
				if id, ok := m["assetId"].(string); ok && id != "" {
					out[id] = true
				}
			}
		}
	}
}

// snapshotKey mengembalikan kunci storage snapshot HTML versi n.
func snapshotKey(invitationID uuid.UUID, version int) string {
	return fmt.Sprintf("invitations/%s/v%d.html", invitationID.String(), version)
}

// ogKey mengembalikan kunci storage OG image versi n.
func ogKey(invitationID uuid.UUID, version int) string {
	return fmt.Sprintf("invitations/%s/v%d-og.png", invitationID.String(), version)
}

// checkSnapshotBudget menegakkan anggaran ukuran snapshot publish
// (render.MaxSnapshotBytes = 100 KB, design §6 butir 7) sebagai
// PENGAMAN terakhir (QA-BEBAS-01): dedup ornamen di renderer menahan
// komposisi stiker yang wajar, tetapi config sah yang tetap melewati
// anggaran sesudah dedup (mis. puluhan set ornamen berbeda sekaligus)
// harus GAGAL publish dengan error yang jelas — bukan snapshot jebol
// yang tersaji diam-diam. Pratinjau TIDAK ditegakkan (draft tetap bisa
// dilihat); yang dilarang hanya membekukannya sebagai terbitan.
// Pesan sengaja menghindari kata pemicu errStatus ("kuota"/"melebihi"
// -> 403, "tidak bisa" -> 409): penolakan anggaran adalah 400.
func checkSnapshotBudget(label string, size int) error {
	if size > render.MaxSnapshotBytes {
		return fmt.Errorf("%s %d byte melewati anggaran snapshot %d byte (100 KB) — kurangi elemen berat (mis. jumlah stiker ornamen di block bebas) lalu publish ulang", label, size, render.MaxSnapshotBytes)
	}
	return nil
}

// ---------- Publish ----------

// PublishResult adalah hasil publish.
type PublishResult struct {
	Invitation sqlc.Invitation `json:"invitation"`
	Version    int             `json:"version"`
	HTMLBytes  int             `json:"html_bytes"`
	HTMLURL    string          `json:"html_url"`
	OGBytes    int             `json:"og_bytes"`
	RenderMs   int64           `json:"render_ms"`
	// Variants adalah kunci varian segmen yang ikut dirender pada publish
	// ini (Split Invitation, migrasi 00017); kosong bila tidak ada varian.
	Variants []string `json:"variants,omitempty"`
}

// Publish merender snapshot, menyimpan HTML+OG ke storage, mencatat versi,
// dan mengaktifkan undangan. Urutan: render -> simpan storage -> transaksi
// DB (versi + status) -> purge. Bila DB gagal setelah storage tersimpan,
// objek berversi yatim di storage tidak berbahaya (kunci berversi, tidak
// pernah ditunjuk current_version).
func (s *Service) Publish(ctx context.Context, userID, id uuid.UUID) (*PublishResult, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if inv.Status != "draft" && inv.Status != "published" {
		return nil, fmt.Errorf("undangan berstatus %s tidak bisa dipublish (harus draft/published)", inv.Status)
	}
	if s.Renderer == nil {
		return nil, fmt.Errorf("renderer belum dikonfigurasi")
	}
	if s.Storage == nil {
		return nil, fmt.Errorf("storage belum dikonfigurasi")
	}
	snap, err := s.buildSnapshotFromRows(ctx, inv)
	if err != nil {
		return nil, err
	}
	// Poster wajib untuk video (design-references §2B.3): section video
	// tanpa poster yang resolvable tidak bisa diterbitkan.
	for _, sec := range snap.Sections {
		if !sec.Enabled {
			continue
		}
		if sec.Type == "video" {
			posterID := cfgStr(sec.Config, "posterAssetId")
			if posterID == "" {
				return nil, fmt.Errorf("section video butuh poster (posterAssetId wajib, lihat design §2B.3)")
			}
			if _, ok := snap.Assets[posterID]; !ok {
				return nil, fmt.Errorf("section video: poster %s belum siap/bukan milik undangan ini", posterID)
			}
		}
	}
	version := int(inv.CurrentVersion) + 1
	snap.Version = version
	html, htmlBytes, renderDur, err := s.Renderer.RenderHTML(snap)
	if err != nil {
		return nil, err
	}
	if err := checkSnapshotBudget("snapshot HTML", htmlBytes); err != nil {
		return nil, err
	}
	ogBytes, err := render.RenderOG(snap)
	if err != nil {
		return nil, fmt.Errorf("OG image: %w", err)
	}
	htmlKey := snapshotKey(inv.ID, version)
	if err := s.Storage.Put(ctx, htmlKey, strings.NewReader(html), "text/html; charset=utf-8"); err != nil {
		return nil, fmt.Errorf("simpan snapshot HTML: %w", err)
	}
	if err := s.Storage.Put(ctx, ogKey(inv.ID, version), bytes.NewReader(ogBytes), "image/png"); err != nil {
		return nil, fmt.Errorf("simpan OG image: %w", err)
	}
	// Varian segmen (Split Invitation): render + simpan snapshot per
	// varian untuk versi yang sama, SEBELUM transaksi DB — kegagalan di
	// sini menggagalkan publish secara keseluruhan (objek storage yatim
	// berversi tidak berbahaya, sama seperti snapshot basis).
	variantRows, err := s.renderVariantSnapshots(ctx, inv, version)
	if err != nil {
		return nil, err
	}
	variantKeys := make([]string, 0, len(variantRows))
	for _, v := range variantRows {
		variantKeys = append(variantKeys, v.Key)
	}
	snapBytes, err := snap.MarshalSnapshot()
	if err != nil {
		return nil, err
	}
	var updated sqlc.Invitation
	now := time.Now()
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := q.CreateVersion(ctx, sqlc.CreateVersionParams{
			InvitationID: inv.ID,
			Version:      int32(version),
			Snapshot:     snapBytes,
			CreatedBy:    uuidToPgtype(userID),
		}); err != nil {
			return fmt.Errorf("catat versi: %w", err)
		}
		if _, err := q.SetInvitationCurrentVersion(ctx, sqlc.SetInvitationCurrentVersionParams{
			ID: inv.ID, CurrentVersion: int32(version),
		}); err != nil {
			return fmt.Errorf("set current_version: %w", err)
		}
		n, err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{
			ID: inv.ID, Status: "published", PublishedAt: &now, Status_2: inv.Status,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("status undangan berubah bersamaan (coba lagi)")
		}
		v, err := q.GetInvitationByID(ctx, inv.ID)
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	purge := []string{s.invitationURL(inv.Slug), s.ogURL(inv.Slug)}
	for _, k := range variantKeys {
		purge = append(purge, s.ogURL(inv.Slug)+"?v="+k)
	}
	s.purgeURLs(purge...)
	s.audit(ctx, &userID, "invitation.published", "invitation", id.String(), map[string]any{"version": version, "html_bytes": htmlBytes})
	s.log().InfoContext(ctx, "undangan dipublish", slog.String("slug", inv.Slug), slog.Int("version", version), slog.Int("html_bytes", htmlBytes), slog.Duration("render", renderDur))
	return &PublishResult{
		Invitation: updated, Version: version, HTMLBytes: htmlBytes,
		HTMLURL: s.invitationURL(inv.Slug), OGBytes: len(ogBytes), RenderMs: renderDur.Milliseconds(),
		Variants: variantKeys,
	}, nil
}

func (s *Service) ogURL(slug string) string {
	base := strings.TrimSuffix(s.BaseURL, "/")
	if base == "" {
		return "/i/" + slug + "/og.png"
	}
	return base + "/i/" + slug + "/og.png"
}

// Suspend menonaktifkan undangan terpublish + purge cache (temuan Rizky:
// suspend/hapus harus menginvalidasi cache renderer secara aktif).
func (s *Service) Suspend(ctx context.Context, userID, id uuid.UUID) (sqlc.Invitation, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return sqlc.Invitation{}, err
	}
	if inv.Status != "published" {
		return sqlc.Invitation{}, fmt.Errorf("hanya undangan published yang bisa di-suspend (status %s)", inv.Status)
	}
	var updated sqlc.Invitation
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{
			ID: inv.ID, Status: "suspended", PublishedAt: inv.PublishedAt, Status_2: "published",
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("status undangan berubah bersamaan")
		}
		v, err := q.GetInvitationByID(ctx, inv.ID)
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		return sqlc.Invitation{}, err
	}
	s.purgeURLs(s.invitationURL(inv.Slug), s.ogURL(inv.Slug))
	s.audit(ctx, &userID, "invitation.suspended", "invitation", id.String(), nil)
	return updated, nil
}

// Unpublish mengembalikan undangan terpublish ke draft + purge cache.
func (s *Service) Unpublish(ctx context.Context, userID, id uuid.UUID) (sqlc.Invitation, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return sqlc.Invitation{}, err
	}
	if inv.Status != "published" {
		return sqlc.Invitation{}, fmt.Errorf("hanya undangan published yang bisa di-unpublish (status %s)", inv.Status)
	}
	var updated sqlc.Invitation
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{
			ID: inv.ID, Status: "draft", PublishedAt: nil, Status_2: "published",
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("status undangan berubah bersamaan")
		}
		v, err := q.GetInvitationByID(ctx, inv.ID)
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		return sqlc.Invitation{}, err
	}
	s.purgeURLs(s.invitationURL(inv.Slug), s.ogURL(inv.Slug))
	s.audit(ctx, &userID, "invitation.unpublished", "invitation", id.String(), nil)
	return updated, nil
}

// Resume mengaktifkan kembali undangan yang di-suspend (tanpa render ulang —
// snapshot terakhir tetap berlaku; purge agar edge mengambil ulang).
func (s *Service) Resume(ctx context.Context, userID, id uuid.UUID) (sqlc.Invitation, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return sqlc.Invitation{}, err
	}
	if inv.Status != "suspended" {
		return sqlc.Invitation{}, fmt.Errorf("hanya undangan suspended yang bisa dilanjutkan (status %s)", inv.Status)
	}
	if inv.CurrentVersion == 0 {
		return sqlc.Invitation{}, fmt.Errorf("undangan belum pernah dipublish")
	}
	var updated sqlc.Invitation
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{
			ID: inv.ID, Status: "published", PublishedAt: inv.PublishedAt, Status_2: "suspended",
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("status undangan berubah bersamaan")
		}
		v, err := q.GetInvitationByID(ctx, inv.ID)
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		return sqlc.Invitation{}, err
	}
	s.purgeURLs(s.invitationURL(inv.Slug), s.ogURL(inv.Slug))
	s.audit(ctx, &userID, "invitation.resumed", "invitation", id.String(), nil)
	return updated, nil
}

// ---------- Versi ----------

// ListVersions mengambil 20 versi terakhir.
func (s *Service) ListVersions(ctx context.Context, userID, id uuid.UUID) ([]sqlc.InvitationVersion, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	var rows []sqlc.InvitationVersion
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListVersionsByInvitation(ctx, sqlc.ListVersionsByInvitationParams{
			InvitationID: id, Limit: 20,
		})
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []sqlc.InvitationVersion{}
	}
	return rows, nil
}

// Rollback memulihkan tampilan persis snapshot versi lama: data + sections
// dari snapshot itu ditulis kembali sebagai draft, lalu dipublish sebagai
// versi baru (riwayat tidak pernah dihapus).
//
// BATASAN YANG DISENGAJA (docs/backlog.md): yang dipulihkan hanya BASIS.
// invitation_versions hanya menyimpan snapshot basis, jadi section +
// timpaan data varian TIDAK ikut dipulihkan ke keadaan versi lama —
// Publish di akhir merender varian dari keadaan terkininya. Mengubah ini
// butuh skema versioning per varian; tidak dipaksakan di sini agar
// riwayat versi basis yang sudah berjalan tidak rusak.
func (s *Service) Rollback(ctx context.Context, userID, id uuid.UUID, version int) (*PublishResult, error) {
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	var snapBytes []byte
	err = db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := q.GetVersion(ctx, sqlc.GetVersionParams{InvitationID: id, Version: int32(version)})
		if err != nil {
			return err
		}
		snapBytes = v.Snapshot
		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("versi %d tidak ditemukan", version)
		}
		return nil, err
	}
	snap, err := render.ParseSnapshot(snapBytes)
	if err != nil {
		return nil, err
	}
	// Tulis data + sections dari snapshot sebagai draft saat ini.
	// Normalisasi dulu (QA-EDT-01): snapshot lama menyimpan field URL
	// opsional kosong sebagai "" (struct tanpa omitempty); tanpa
	// normalisasi, Publish di bawah memvalidasi ulang dan menolak 400.
	dataJSON, _ := json.Marshal(snap.Data)
	dataJSON, err = validate.NormalizeInvitationData(dataJSON)
	if err != nil {
		return nil, err
	}
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := q.UpsertInvitationData(ctx, sqlc.UpsertInvitationDataParams{
			InvitationID: id, Data: dataJSON,
		}); err != nil {
			return err
		}
		if err := q.DeleteSectionsByInvitation(ctx, id); err != nil {
			return err
		}
		for i, sec := range snap.Sections {
			cfg, _ := json.Marshal(sec.Config)
			if _, err := q.InsertSection(ctx, sqlc.InsertSectionParams{
				InvitationID: id, Type: sec.Type, Variant: sec.Variant,
				Position: int32(i), IsEnabled: sec.Enabled, Config: cfg,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = inv
	s.audit(ctx, &userID, "invitation.rollback", "invitation", id.String(), map[string]any{"from_version": version})
	return s.Publish(ctx, userID, id)
}

// Preview merender draft saat ini menjadi HTML tanpa menyimpan versi
// (pratinjau editor = renderer yang sama dengan produksi, PRD-v2 §5.5).
func (s *Service) Preview(ctx context.Context, userID, id uuid.UUID) (string, int, error) {
	if s.Renderer == nil {
		return "", 0, fmt.Errorf("renderer belum dikonfigurasi")
	}
	snap, err := s.BuildSnapshot(ctx, userID, id)
	if err != nil {
		return "", 0, err
	}
	html, size, _, err := s.Renderer.RenderHTML(snap)
	if err != nil {
		return "", 0, err
	}
	return html, size, nil
}

// ---------- Penyajian publik (dipakai internal/public) ----------

// LoadPublishedBySlug mengambil undangan published berdasarkan slug
// (pool sistem; tanpa konteks tenant user).
func (s *Service) LoadPublishedBySlug(ctx context.Context, slug string) (sqlc.Invitation, error) {
	if s.SystemPool == nil {
		return sqlc.Invitation{}, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	inv, err := q.GetInvitationBySlug(ctx, slug)
	if err != nil {
		if err == pgx.ErrNoRows {
			return inv, fmt.Errorf("undangan tidak ditemukan")
		}
		return inv, err
	}
	if inv.Status != "published" {
		return inv, fmt.Errorf("undangan tidak tersedia")
	}
	if inv.ExpiresAt != nil && time.Now().After(*inv.ExpiresAt) {
		return inv, fmt.Errorf("undangan tidak tersedia")
	}
	return inv, nil
}

// LoadSnapshot mengambil snapshot JSON versi aktif (dipakai data publik).
func (s *Service) LoadSnapshot(ctx context.Context, inv sqlc.Invitation) (*render.Snapshot, error) {
	if s.SystemPool == nil {
		return nil, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	v, err := q.GetVersion(ctx, sqlc.GetVersionParams{
		InvitationID: inv.ID, Version: inv.CurrentVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("snapshot versi aktif tidak ditemukan: %w", err)
	}
	snap, err := render.ParseSnapshot(v.Snapshot)
	if err != nil {
		return nil, err
	}
	snap.BaseURL = s.BaseURL
	return snap, nil
}

// LoadSnapshotHTML mengambil HTML snapshot versi aktif dari storage;
// fallback: render ulang dari snapshot JSON di DB bila objek storage hilang
// (mis. direktori dev terhapus — undangan tetap tayang).
func (s *Service) LoadSnapshotHTML(ctx context.Context, inv sqlc.Invitation) (string, error) {
	if s.Storage != nil && inv.CurrentVersion > 0 {
		rc, _, err := s.Storage.Get(ctx, snapshotKey(inv.ID, int(inv.CurrentVersion)))
		if err == nil {
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err == nil {
				return string(b), nil
			}
		}
		s.log().WarnContext(ctx, "snapshot storage tidak terbaca, fallback render dari DB",
			slog.String("slug", inv.Slug), slog.Any("error", err))
	}
	// Fallback: render dari snapshot JSON versi aktif.
	q := sqlc.New(s.SystemPool)
	v, err := q.GetVersion(ctx, sqlc.GetVersionParams{
		InvitationID: inv.ID, Version: inv.CurrentVersion,
	})
	if err != nil {
		return "", fmt.Errorf("snapshot versi aktif tidak ditemukan: %w", err)
	}
	snap, err := render.ParseSnapshot(v.Snapshot)
	if err != nil {
		return "", err
	}
	snap.BaseURL = s.BaseURL
	html, _, _, err := s.Renderer.RenderHTML(snap)
	if err != nil {
		return "", err
	}
	return html, nil
}

// LoadSnapshotForLang merender ulang snapshot versi aktif dalam bahasa
// tertentu (dipakai ?lang=en bila paket mengizinkan dual_language).
func (s *Service) LoadSnapshotForLang(ctx context.Context, inv sqlc.Invitation, lang string) (string, error) {
	if s.SystemPool == nil || s.Renderer == nil {
		return "", fmt.Errorf("penyaji tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	v, err := q.GetVersion(ctx, sqlc.GetVersionParams{
		InvitationID: inv.ID, Version: inv.CurrentVersion,
	})
	if err != nil {
		return "", err
	}
	snap, err := render.ParseSnapshot(v.Snapshot)
	if err != nil {
		return "", err
	}
	snap.Lang = lang
	snap.BaseURL = s.BaseURL
	html, _, _, err := s.Renderer.RenderHTML(snap)
	if err != nil {
		return "", err
	}
	return html, nil
}

// LoadOGBytes mengambil PNG OG versi aktif dari storage (fallback: render).
func (s *Service) LoadOGBytes(ctx context.Context, inv sqlc.Invitation) ([]byte, error) {
	if s.Storage != nil && inv.CurrentVersion > 0 {
		rc, _, err := s.Storage.Get(ctx, ogKey(inv.ID, int(inv.CurrentVersion)))
		if err == nil {
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err == nil {
				return b, nil
			}
		}
	}
	q := sqlc.New(s.SystemPool)
	v, err := q.GetVersion(ctx, sqlc.GetVersionParams{
		InvitationID: inv.ID, Version: inv.CurrentVersion,
	})
	if err != nil {
		return nil, err
	}
	snap, err := render.ParseSnapshot(v.Snapshot)
	if err != nil {
		return nil, err
	}
	return render.RenderOG(snap)
}

// ---------- util ----------

func cfgStr(cfg map[string]any, key string) string {
	if v, ok := cfg[key].(string); ok {
		return v
	}
	return ""
}

func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
