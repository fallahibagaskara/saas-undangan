// Package invitations mengatur siklus hidup undangan: dibuat dari order
// yang sudah dibayar, diedit (data + sections terstruktur), dipublish
// menjadi snapshot HTML statis, dan disajikan publik. Semua akses tenant
// lewat db.WithTenantTx/WithTenantRead (RLS); jalur sistem (fulfillment,
// penyaji publik) memakai pool worker + policy khusus.
package invitations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/cloudflare"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// Service adalah layanan undangan.
type Service struct {
	Pool       *pgxpool.Pool // peran api (tenant)
	SystemPool *pgxpool.Pool // peran worker (publik + fulfillment); boleh nil di test unit
	Storage    media.Storage
	Purger     *cloudflare.Purger
	Renderer   *render.Renderer
	Logger     *slog.Logger
	Audit      *audit.Writer
	BaseURL    string
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// ---------- Slug ----------

var slugRe = regexp.MustCompile(`^[a-z0-9-]{3,40}$`)

var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "www": true, "app": true, "dashboard": true,
	"login": true, "register": true, "panel": true, "static": true, "assets": true,
	"media": true, "i": true, "og": true, "healthz": true, "readyz": true,
	"v1": true, "support": true, "help": true, "mail": true, "ftp": true,
	"blog": true, "shop": true, "pay": true, "billing": true, "root": true,
	"system": true, "null": true, "undefined": true, "test": true, "demo": true,
	"webhook": true, "callback": true, "auth": true, "invite": true,
	"undangan": true, "platform": true, "saas": true, "cdn": true, "status": true,
	"about": true, "pricing": true, "harga": true, "tema": true, "template": true,
	"studio": true, "editor": true, "account": true, "settings": true,
	"profile": true, "user": true, "users": true, "order": true, "orders": true,
	"payment": true, "payments": true, "gift": true, "rsvp": true, "wishes": true,
	"guest": true, "guests": true, "event": true, "events": true, "wedding": true,
	"nikah": true, "sitemap": true, "robots": true, "favicon": true,
	// Segmen statis rute publik Turnstile (/v1/public/turnstile-*) —
	// slug yang sama akan tertimpa rute itu dan data publiknya hilang.
	"turnstile-config": true, "turnstile-widget": true,
}

// ValidateSlug memeriksa format + daftar terlarang slug.
func ValidateSlug(slug string) error {
	if !slugRe.MatchString(slug) {
		return fmt.Errorf("slug harus 3-40 karakter huruf kecil/angka/tanda hubung")
	}
	if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") || strings.Contains(slug, "--") {
		return fmt.Errorf("slug tidak boleh diawali/diakhiri tanda hubung atau mengandung hubung ganda")
	}
	if reservedSlugs[slug] {
		return fmt.Errorf("slug %q tidak tersedia", slug)
	}
	return nil
}

// generateSlug membuat slug unik sementara untuk undangan hasil fulfillment
// (user menggantinya nanti lewat editor).
func generateSlug() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "und-" + hex.EncodeToString(b[:])
}

// ---------- Section default ----------

// DefaultSections adalah 9 section baku undangan baru (PRD-v2 §5.5).
func DefaultSections() []SectionInput {
	return []SectionInput{
		{Type: "cover", Variant: "default", Enabled: true, Config: json.RawMessage(`{"latar":"ornamen","showCountdown":true}`)},
		{Type: "couple", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showParents":true,"layout":"potret"}`)},
		{Type: "events", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showMaps":true,"showCalendar":true}`)},
		{Type: "gallery", Variant: "default", Enabled: true, Config: json.RawMessage(`{"layout":"grid","assetIds":[]}`)},
		{Type: "story", Variant: "default", Enabled: true, Config: json.RawMessage(`{"entries":[]}`)},
		{Type: "rsvp", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showGuestCount":true,"maxGuests":2}`)},
		{Type: "wishes", Variant: "default", Enabled: true, Config: json.RawMessage(`{"moderated":true,"limit":20}`)},
		{Type: "gift", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showAccounts":true,"showQR":true}`)},
		{Type: "closing", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showCharacter":true,"characterPose":"dadah"}`)},
	}
}

// MinimalSections adalah susunan "Mulai dari Kosong" (Fase B,
// design/editor-evolution.md §4.4): undangan lahir dengan cover
// minimal SAJA. Cover tidak boleh absen — momen Buka Undangan adalah
// pola inti produk dan HasCover mengunci halaman darinya; isinya
// boleh diganti/ditambah block (termasuk block bebas) sesudahnya
// lewat editor seperti biasa. Tema awal sama dengan jalur template
// (arunika, netral bawaan — lihat CreateFromOrderTx).
func MinimalSections() []SectionInput {
	return []SectionInput{
		{Type: "cover", Variant: "default", Enabled: true, Config: json.RawMessage(`{"latar":"ornamen"}`)},
	}
}

// Mode pembuatan undangan dari order (kontrak POST /v1/invitations).
const (
	CreateModeTemplate = "template" // 9 section baku DefaultSections
	CreateModeKosong   = "kosong"   // Mulai dari Kosong: cover minimal saja
)

// SectionInput adalah satu section dari klien (editor).
type SectionInput struct {
	Type    string          `json:"type"`
	Variant string          `json:"variant"`
	Enabled bool            `json:"enabled"`
	Config  json.RawMessage `json:"config"`
}

// ---------- Pembuatan dari order (fulfillment) ----------

// CreateFromOrderTx membuat undangan draft dari order yang baru lunas, di
// dalam transaksi fulfillment (q terikat transaksi pemanggil — JANGAN commit
// di sini). Dipanggil payments.fulfillLockedOrder; satu-satunya jalur yang
// mengisi orders.invitation_id. Idempoten per order: bila order sudah punya
// invitation_id, kembalikan undangan itu.
func CreateFromOrderTx(ctx context.Context, q *sqlc.Queries, order sqlc.Order) (sqlc.Invitation, error) {
	return createFromOrderTx(ctx, q, order, DefaultSections())
}

// createFromOrderTx adalah inti CreateFromOrderTx dengan set section
// awal sebagai parameter — satu-satunya perbedaan jalur "Mulai dari
// Kosong" (Fase B) dari jalur template: susunan section awalnya.
// Hak undangan (paket, masa aktif, tautan order) identik.
func createFromOrderTx(ctx context.Context, q *sqlc.Queries, order sqlc.Order, sections []SectionInput) (sqlc.Invitation, error) {
	if order.InvitationID.Valid {
		inv, err := q.GetInvitationByID(ctx, order.InvitationID.Bytes)
		if err == nil {
			return inv, nil
		}
		// invitation_id menunjuk baris yang hilang (seharusnya mustahil) —
		// lanjut buat baru agar order tidak macet tanpa undangan.
	}
	pkg, err := q.GetPackageByID(ctx, order.PackageID)
	if err != nil {
		return sqlc.Invitation{}, fmt.Errorf("paket order tidak ditemukan: %w", err)
	}
	lim := media.ParseLimits(pkg.Limits)
	var expiresAt *time.Time
	if lim.ActiveMonths != nil {
		t := time.Now().AddDate(0, int(*lim.ActiveMonths), 0)
		expiresAt = &t
	}
	var inv sqlc.Invitation
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		inv, lastErr = q.CreateInvitation(ctx, sqlc.CreateInvitationParams{
			OwnerID:   order.UserID,
			PackageID: pgtype.UUID{Bytes: order.PackageID, Valid: true},
			OrderID:   pgtype.UUID{Bytes: order.ID, Valid: true},
			Slug:      generateSlug(),
			Title:     "Undangan Pernikahan",
			ExpiresAt: expiresAt,
		})
		if lastErr == nil {
			break
		}
		// Slug bentrok (sangat jarang) -> coba slug lain.
		if strings.Contains(lastErr.Error(), "duplicate") || strings.Contains(lastErr.Error(), "unique") {
			continue
		}
		return sqlc.Invitation{}, fmt.Errorf("buat undangan: %w", lastErr)
	}
	if lastErr != nil {
		return sqlc.Invitation{}, fmt.Errorf("buat undangan setelah 5 percobaan: %w", lastErr)
	}
	// Data awal + section default.
	if _, err := q.UpsertInvitationData(ctx, sqlc.UpsertInvitationDataParams{
		InvitationID: inv.ID,
		Data:         []byte(`{"themeSlug":"arunika","motionPreset":"lembut"}`),
	}); err != nil {
		return sqlc.Invitation{}, fmt.Errorf("data awal undangan: %w", err)
	}
	for i, sec := range sections {
		if _, err := q.InsertSection(ctx, sqlc.InsertSectionParams{
			InvitationID: inv.ID,
			Type:         sec.Type,
			Variant:      sec.Variant,
			Position:     int32(i),
			IsEnabled:    sec.Enabled,
			Config:       sec.Config,
		}); err != nil {
			return sqlc.Invitation{}, fmt.Errorf("section default %s: %w", sec.Type, err)
		}
	}
	if _, err := q.LinkOrderInvitation(ctx, sqlc.LinkOrderInvitationParams{
		ID:           order.ID,
		InvitationID: pgtype.UUID{Bytes: inv.ID, Valid: true},
	}); err != nil {
		return sqlc.Invitation{}, fmt.Errorf("taut order-undangan: %w", err)
	}
	return inv, nil
}

// ---------- CRUD tenant ----------

// CreateFromOrder adalah jalur owner (POST /v1/invitations): buat undangan
// dari order miliknya yang sudah fulfilled tapi belum punya undangan
// (mis. order lunas sebelum fitur ini ada). Bila order sudah punya undangan,
// kembalikan undangan itu (idempoten).
func (s *Service) CreateFromOrder(ctx context.Context, userID, orderID uuid.UUID, slug, title string) (sqlc.Invitation, error) {
	return s.CreateFromOrderMode(ctx, userID, orderID, slug, title, CreateModeTemplate)
}

// CreateFromOrderMode adalah CreateFromOrder dengan mode susunan awal:
// CreateModeTemplate (bawaan, 9 section baku) atau CreateModeKosong
// ("Mulai dari Kosong" Fase B — cover minimal saja, MinimalSections).
// Mode hanya berarti saat undangan BENAR-BENAR dibuat: jalur idempoten
// (order sudah punya undangan) mengembalikan undangan yang ada apa
// adanya, mode diabaikan. Fulfillment pembayaran TIDAK memakai mode
// ini — ia selalu jalur template lewat CreateFromOrderTx, agar order
// yang lunas otomatis selalu menghasilkan undangan utuh.
func (s *Service) CreateFromOrderMode(ctx context.Context, userID, orderID uuid.UUID, slug, title, mode string) (sqlc.Invitation, error) {
	switch mode {
	case "", CreateModeTemplate:
		mode = CreateModeTemplate
	case CreateModeKosong:
	default:
		return sqlc.Invitation{}, fmt.Errorf("mode pembuatan tidak dikenal: %q (pakai %q atau %q)", mode, CreateModeTemplate, CreateModeKosong)
	}
	if slug != "" {
		if err := ValidateSlug(slug); err != nil {
			return sqlc.Invitation{}, err
		}
	}
	if title == "" {
		title = "Undangan Pernikahan"
	}
	var out sqlc.Invitation
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		order, err := q.GetOrderByID(ctx, orderID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("order tidak ditemukan")
			}
			return err
		}
		if order.UserID != userID {
			return fmt.Errorf("order tidak ditemukan")
		}
		if order.Status != "fulfilled" {
			return fmt.Errorf("order belum lunas (status %s)", order.Status)
		}
		if order.InvitationID.Valid {
			inv, err := q.GetInvitationByID(ctx, order.InvitationID.Bytes)
			if err != nil {
				return err
			}
			out = inv
			return nil
		}
		pkg, err := q.GetPackageByID(ctx, order.PackageID)
		if err != nil {
			return err
		}
		lim := media.ParseLimits(pkg.Limits)
		if lim.Invitations != nil {
			n, err := q.CountInvitationsByOwner(ctx, userID)
			if err != nil {
				return err
			}
			if n >= *lim.Invitations {
				return fmt.Errorf("kuota undangan paket tercapai (%d)", *lim.Invitations)
			}
		}
		sections := DefaultSections()
		if mode == CreateModeKosong {
			sections = MinimalSections()
		}
		inv, err := createFromOrderTx(ctx, q, order, sections)
		if err != nil {
			return err
		}
		if slug != "" {
			// Slug pilihan user menimpa slug acak fulfillment.
			updated, err := q.UpdateInvitationMeta(ctx, sqlc.UpdateInvitationMetaParams{
				ID: inv.ID, Title: title, Slug: slug,
			})
			if err != nil {
				return fmt.Errorf("pasang slug: %w", err)
			}
			inv = updated
		} else if title != "Undangan Pernikahan" {
			updated, err := q.UpdateInvitationMeta(ctx, sqlc.UpdateInvitationMetaParams{
				ID: inv.ID, Title: title, Slug: inv.Slug,
			})
			if err != nil {
				return err
			}
			inv = updated
		}
		out = inv
		return nil
	})
	if err != nil {
		return sqlc.Invitation{}, err
	}
	s.audit(ctx, &userID, "invitation.created", "invitation", out.ID.String(), map[string]any{"order_id": orderID.String(), "slug": out.Slug, "mode": mode})
	return out, nil
}

// ListThemes mengambil katalog tema aktif (QA-EDT-02). Tema adalah katalog
// publik read-only (GRANT SELECT, tanpa RLS) — tidak ada data sensitif;
// dashboard tidak lagi menulis daftar tema dari seed di kode.
func (s *Service) ListThemes(ctx context.Context) ([]sqlc.Theme, error) {
	rows, err := sqlc.New(s.Pool).ListActiveThemes(ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []sqlc.Theme{}
	}
	return rows, nil
}

// ListMedia mengambil aset media milik satu undangan (QA-EDT-03) agar
// pustaka media dashboard tidak hanya tahu aset perangkat ini. Tenant
// terisolasi via s.Get + RLS (owner_id di WHERE query aplikasi juga
// ditegakkan oleh policy media_assets_owner).
func (s *Service) ListMedia(ctx context.Context, userID, invitationID uuid.UUID, limit, offset int) ([]sqlc.MediaAsset, int64, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var rows []sqlc.MediaAsset
	var total int64
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.CountMediaAssetsByInvitation(ctx, pgtype.UUID{Bytes: invitationID, Valid: true})
		if err != nil {
			return err
		}
		total = n
		r, err := q.ListMediaAssetsByInvitation(ctx, sqlc.ListMediaAssetsByInvitationParams{
			InvitationID: pgtype.UUID{Bytes: invitationID, Valid: true}, Limit: int32(limit), Offset: int32(offset),
		})
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if rows == nil {
		rows = []sqlc.MediaAsset{}
	}
	return rows, total, nil
}

// Get mengambil satu undangan milik user.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (sqlc.Invitation, error) {
	var inv sqlc.Invitation
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := q.GetInvitationByID(ctx, id)
		if err != nil {
			return err
		}
		inv = v
		return nil
	})
	if err != nil {
		if err == pgx.ErrNoRows {
			return inv, fmt.Errorf("undangan tidak ditemukan")
		}
		return inv, err
	}
	return inv, nil
}

// List mengambil daftar undangan milik user.
func (s *Service) List(ctx context.Context, userID uuid.UUID, limit, offset int) ([]sqlc.Invitation, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var items []sqlc.Invitation
	var total int64
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.CountInvitationsByOwner(ctx, userID)
		if err != nil {
			return err
		}
		total = n
		rows, err := q.ListInvitationsByOwner(ctx, sqlc.ListInvitationsByOwnerParams{
			OwnerID: userID, Limit: int32(limit), Offset: int32(offset),
		})
		if err != nil {
			return err
		}
		items = rows
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []sqlc.Invitation{}
	}
	return items, total, nil
}

// UpdateMeta mengubah judul/slug. Ganti slug memicu purge URL lama + baru.
func (s *Service) UpdateMeta(ctx context.Context, userID, id uuid.UUID, title, slug string) (sqlc.Invitation, error) {
	if err := ValidateSlug(slug); err != nil {
		return sqlc.Invitation{}, err
	}
	if strings.TrimSpace(title) == "" {
		return sqlc.Invitation{}, fmt.Errorf("judul tidak boleh kosong")
	}
	old, err := s.Get(ctx, userID, id)
	if err != nil {
		return sqlc.Invitation{}, err
	}
	var updated sqlc.Invitation
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := q.UpdateInvitationMeta(ctx, sqlc.UpdateInvitationMetaParams{
			ID: id, Title: title, Slug: slug,
		})
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return sqlc.Invitation{}, fmt.Errorf("slug %q sudah dipakai", slug)
		}
		return sqlc.Invitation{}, err
	}
	if old.Slug != slug && old.Status == "published" {
		s.purgeURLs(s.invitationURL(old.Slug), s.invitationURL(slug))
	}
	s.audit(ctx, &userID, "invitation.meta_updated", "invitation", id.String(), map[string]any{"slug": slug})
	return updated, nil
}

// PatchMeta mengubah sebagian judul/slug: hanya field yang dikirim (pointer
// non-nil) yang berubah; field lain mempertahankan nilai lama. Validasi
// per-field sama seperti UpdateMeta. Body kosong ({}) adalah no-op yang
// mengembalikan undangan saat ini.
func (s *Service) PatchMeta(ctx context.Context, userID, id uuid.UUID, title, slug *string) (sqlc.Invitation, error) {
	old, err := s.Get(ctx, userID, id)
	if err != nil {
		return sqlc.Invitation{}, err
	}
	newTitle, newSlug := old.Title, old.Slug
	changed := []string{}
	if title != nil {
		if strings.TrimSpace(*title) == "" {
			return sqlc.Invitation{}, fmt.Errorf("judul tidak boleh kosong")
		}
		newTitle = *title
		changed = append(changed, "title")
	}
	if slug != nil {
		if err := ValidateSlug(*slug); err != nil {
			return sqlc.Invitation{}, err
		}
		newSlug = *slug
		changed = append(changed, "slug")
	}
	if len(changed) == 0 {
		return old, nil
	}
	var updated sqlc.Invitation
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := q.UpdateInvitationMeta(ctx, sqlc.UpdateInvitationMetaParams{
			ID: id, Title: newTitle, Slug: newSlug,
		})
		if err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return sqlc.Invitation{}, fmt.Errorf("slug %q sudah dipakai", newSlug)
		}
		return sqlc.Invitation{}, err
	}
	if old.Slug != newSlug && old.Status == "published" {
		s.purgeURLs(s.invitationURL(old.Slug), s.invitationURL(newSlug))
	}
	s.audit(ctx, &userID, "invitation.meta_updated", "invitation", id.String(), map[string]any{"slug": newSlug, "patched": changed})
	return updated, nil
}

// ---------- Data & sections ----------

// GetData mengambil invitation_data ({} bila belum ada).
func (s *Service) GetData(ctx context.Context, userID, id uuid.UUID) (json.RawMessage, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	var raw []byte
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		d, err := q.GetInvitationData(ctx, id)
		if err != nil {
			if err == pgx.ErrNoRows {
				raw = []byte("{}")
				return nil
			}
			return err
		}
		raw = d.Data
		return nil
	})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// UpdateData memvalidasi & menyimpan invitation_data.
//
// Normalisasi dulu (QA-EDT-01): string kosong "" ≡ field tidak ada —
// form dashboard yang dikosongkan mengirim "" untuk musicUrl/mapsUrl
// dsb.; tanpa normalisasi nilai itu gagal pola skema saat publish/
// rollback memvalidasi ulang. Nilai non-kosong tetap divalidasi penuh.
func (s *Service) UpdateData(ctx context.Context, userID, id uuid.UUID, raw json.RawMessage) (json.RawMessage, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	raw, err := validate.NormalizeInvitationData(raw)
	if err != nil {
		return nil, err
	}
	if err := validate.ValidateInvitationData(raw); err != nil {
		return nil, err
	}
	// Tema harus ada di katalog; dual_language menentukan nasib blok `en`.
	var d render.InvitationData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("data bukan JSON valid: %w", err)
	}
	themeSlug := d.ThemeSlug
	if themeSlug == "" {
		themeSlug = "arunika"
	}
	var cleaned json.RawMessage = raw
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		inv, err := q.GetInvitationByID(ctx, id)
		if err != nil {
			return err
		}
		if _, err := q.GetThemeBySlug(ctx, themeSlug); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("tema %q tidak ditemukan", themeSlug)
			}
			return err
		}
		// Dual bahasa: bila paket tidak mengizinkan, blok `en` dihapus
		// diam-diam agar tidak tersimpan data yang tak bisa tayang.
		if d.En != nil && inv.PackageID.Valid {
			pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
			if err != nil {
				return err
			}
			lim := media.ParseLimits(pkg.Limits)
			if !lim.DualLanguage {
				var m map[string]any
				if err := json.Unmarshal(raw, &m); err == nil {
					delete(m, "en")
					b, _ := json.Marshal(m)
					cleaned = b
				}
			}
		}
		if _, err := q.UpsertInvitationData(ctx, sqlc.UpsertInvitationDataParams{
			InvitationID: id, Data: cleaned,
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "invitation.data_updated", "invitation", id.String(), nil)
	return cleaned, nil
}

// GetSections mengambil daftar section terurut.
func (s *Service) GetSections(ctx context.Context, userID, id uuid.UUID) ([]sqlc.InvitationSection, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	var rows []sqlc.InvitationSection
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListSectionsByInvitation(ctx, id)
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
		rows = []sqlc.InvitationSection{}
	}
	return rows, nil
}

// ReplaceSections mengganti SELURUH daftar section secara atomik (editor
// autosave per section tetap memakai endpoint ini dengan daftar lengkap).
// Validasi: tipe dikenal, JSON Schema per tipe, kuota paket (video,
// karakter, livestream), dan aset yang dirujuk harus ready + milik undangan.
//
// Tipe section BOLEH muncul lebih dari sekali — duplikat section Fase A
// (design/editor-evolution.md §3.3: mis. dua galeri berbeda isi, dua
// block karakter beda pose). Server tidak pernah punya aturan
// tipe-tunggal; yang dulu membatasi hanya dropdown dashboard. Batas
// kerasnya tetap: total 1–30 section + kuota paket di validateSectionList.
func (s *Service) ReplaceSections(ctx context.Context, userID, id uuid.UUID, sections []SectionInput) ([]sqlc.InvitationSection, error) {
	if len(sections) == 0 || len(sections) > 30 {
		return nil, fmt.Errorf("jumlah section harus 1-30")
	}
	inv, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := s.validateSectionList(ctx, userID, inv, sections); err != nil {
		return nil, err
	}
	var out []sqlc.InvitationSection
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if err := q.DeleteSectionsByInvitation(ctx, id); err != nil {
			return err
		}
		out = make([]sqlc.InvitationSection, 0, len(sections))
		for i, sec := range sections {
			variant := sec.Variant
			if variant == "" {
				variant = "default"
			}
			cfg := sec.Config
			if len(cfg) == 0 {
				cfg = json.RawMessage("{}")
			}
			row, err := q.InsertSection(ctx, sqlc.InsertSectionParams{
				InvitationID: id, Type: sec.Type, Variant: variant,
				Position: int32(i), IsEnabled: sec.Enabled, Config: cfg,
			})
			if err != nil {
				return err
			}
			out = append(out, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "invitation.sections_updated", "invitation", id.String(), map[string]any{"count": len(sections)})
	return out, nil
}

// validateSectionList menegakkan aturan lintas-section (kuota & referensi).
func (s *Service) validateSectionList(ctx context.Context, userID uuid.UUID, inv sqlc.Invitation, sections []SectionInput) error {
	var lim media.Limits
	var pkgLimits []byte
	var themeSlug string
	var themeTok validate.DesignToken
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if inv.PackageID.Valid {
			pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
			if err != nil {
				return err
			}
			pkgLimits = pkg.Limits
		}
		// Token tema dimuat untuk aturan rujukan display.accent Fase A:
		// kunci aksen per section hanya boleh merujuk swatch yang
		// didefinisikan tema undangan ini (lihat checkDisplayAccents).
		// Tema varian Split = tema basis (themeSlug field struktural
		// bersama, tidak bisa ditimpa per varian — migrasi 00018), jadi
		// satu pemuatan ini melayani section basis maupun varian.
		dataRaw := []byte("{}")
		if d, err := q.GetInvitationData(ctx, inv.ID); err == nil {
			dataRaw = d.Data
		} else if err != pgx.ErrNoRows {
			return err
		}
		var d struct {
			ThemeSlug string `json:"themeSlug"`
		}
		_ = json.Unmarshal(dataRaw, &d)
		themeSlug = d.ThemeSlug
		if themeSlug == "" {
			themeSlug = "arunika"
		}
		theme, err := q.GetThemeBySlug(ctx, themeSlug)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("tema %q tidak ditemukan", themeSlug)
			}
			return err
		}
		tok, err := validate.ParseDesignToken(theme.Tokens)
		if err != nil {
			return fmt.Errorf("token tema %q tidak valid: %w", themeSlug, err)
		}
		themeTok = tok
		return nil
	})
	if err != nil {
		return err
	}
	lim = media.ParseLimits(pkgLimits)

	charCount, videoCount, bandCount := 0, 0, 0
	assetIDs := map[string]bool{}
	for _, sec := range sections {
		if !validate.KnownSectionType(sec.Type) {
			return fmt.Errorf("tipe section tidak dikenal: %q", sec.Type)
		}
		cfg := sec.Config
		if len(cfg) == 0 {
			cfg = json.RawMessage("{}")
		}
		if err := validate.ValidateSection(sec.Type, cfg); err != nil {
			return fmt.Errorf("section %s: %w", sec.Type, err)
		}
		if !sec.Enabled {
			continue
		}
		var m map[string]any
		_ = json.Unmarshal(cfg, &m)
		switch sec.Type {
		case "character":
			charCount++
			if charCount > 3 {
				return fmt.Errorf("karakter animasi maksimal 3 per undangan")
			}
		case "video":
			videoCount++
			if id, ok := m["assetId"].(string); ok {
				assetIDs[id] = true
			}
		case "mixed-gallery":
			if items, ok := m["items"].([]any); ok {
				for _, it := range items {
					if mm, ok := it.(map[string]any); ok {
						if id, ok := mm["assetId"].(string); ok {
							assetIDs[id] = true
						}
						if mm["kind"] == "video" {
							videoCount++
						}
					}
				}
			}
		case "bebas":
			// Block Bebas Fase B (design/editor-evolution.md §4.5):
			// kuota bidang per undangan + aset elemen gambar ikut cek
			// kepemilikan + stiker pose karakter ikut kuota karakter.
			// Geometri & aturan tombol ditegakkan validateBebasSections
			// (semua section, aktif maupun tidak) di bawah.
			bandCount++
			if bandCount > maxBandPerInvitation {
				return fmt.Errorf("block bebas maksimal %d per undangan", maxBandPerInvitation)
			}
			ids, chars, err := bebasStats(sec.Config)
			if err != nil {
				return err
			}
			for _, id := range ids {
				assetIDs[id] = true
			}
			charCount += chars
		case "livestream":
			if !lim.LiveStreamEmbed {
				return fmt.Errorf("section live streaming butuh paket Tingkat 2+")
			}
		case "cover":
			if m["latar"] == "video" {
				videoCount++
				if id, ok := m["videoAssetId"].(string); ok {
					assetIDs[id] = true
				}
			}
			if id, ok := m["bgAssetId"].(string); ok && id != "" {
				assetIDs[id] = true
			}
		case "couple":
			for _, k := range []string{"bridePhotoAssetId", "groomPhotoAssetId"} {
				if id, ok := m[k].(string); ok && id != "" {
					assetIDs[id] = true
				}
			}
		case "gallery":
			if ids, ok := m["assetIds"].([]any); ok {
				for _, v := range ids {
					if id, ok := v.(string); ok && id != "" {
						assetIDs[id] = true
					}
				}
			}
		}
	}
	// Rujukan display.accent Fase A (semua section, aktif maupun tidak —
	// data tersimpan harus sah, bukan hanya yang sedang tayang).
	if err := checkDisplayAccents(sections, themeTok, themeSlug); err != nil {
		return err
	}
	// Aturan block bebas Fase B (semua section bebas, aktif maupun
	// tidak): geometri, tombol tak tertutup, rujukan swatch elemen teks.
	if err := validateBebasSections(sections, themeTok, themeSlug); err != nil {
		return err
	}
	// Kuota karakter total — sumbangan stiker pose karakter di block
	// bebas dihitung di loop atas; cek di sini menangkap total akhir
	// apa pun urutan section-nya (case character menegakkan di tengah
	// loop untuk jalur murni section karakter).
	if charCount > 3 {
		return fmt.Errorf("karakter animasi maksimal 3 per undangan")
	}
	// Karakter: maksimal 1 per section — dijamin struktur (satu block
	// character = satu section); hitungan total sudah di atas.
	if lim.VideoAssets != nil && int64(videoCount) > *lim.VideoAssets {
		return fmt.Errorf("video %d melebihi kuota paket (%d)", videoCount, *lim.VideoAssets)
	}
	// Aset yang dirujuk harus ready + milik undangan ini.
	if len(assetIDs) > 0 {
		ids := make([]uuid.UUID, 0, len(assetIDs))
		for id := range assetIDs {
			u, err := uuid.Parse(id)
			if err != nil {
				return fmt.Errorf("asset id tidak valid: %q", id)
			}
			ids = append(ids, u)
		}
		if err := s.checkAssetsReady(ctx, userID, inv.ID, ids); err != nil {
			return err
		}
	}
	return nil
}

// checkDisplayAccents menegakkan aturan rujukan display.accent Fase A
// (design/editor-evolution.md §3.1). Fungsi MURNI (tanpa DB) agar bisa
// diuji langsung: untuk setiap section, kunci display.accent selain
// "tema" WAJIB didefinisikan swatches tema undangan. Skema sudah
// membatasi accent ke enum kunci — tidak ada hex dari pengguna yang
// bisa sampai di sini; yang diperiksa di sini adalah RUJUKANNYA ke
// tema yang sebenarnya dipakai undangan ini.
func checkDisplayAccents(sections []SectionInput, tok validate.DesignToken, themeSlug string) error {
	for _, sec := range sections {
		if len(sec.Config) == 0 {
			continue
		}
		var m struct {
			Display *struct {
				Accent string `json:"accent"`
			} `json:"display"`
		}
		if err := json.Unmarshal(sec.Config, &m); err != nil {
			continue // JSON rusak sudah ditolak validasi skema di hulu
		}
		if m.Display == nil || m.Display.Accent == "" {
			continue
		}
		if !tok.AccentSwatchDefined(m.Display.Accent) {
			return fmt.Errorf("section %s: display.accent %q tidak didefinisikan tema %q — tema ini tidak punya swatch %q; pakai \"tema\" atau tema yang mendefinisikannya",
				sec.Type, m.Display.Accent, themeSlug, m.Display.Accent)
		}
	}
	return nil
}

// checkAssetsReady memastikan semua asset id berstatus ready dan milik
// undangan ini (mencegah pengaitan aset orang lain / aset belum jadi).
func (s *Service) checkAssetsReady(ctx context.Context, userID, invitationID uuid.UUID, ids []uuid.UUID) error {
	var rows []sqlc.MediaAsset
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListMediaAssetsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]sqlc.MediaAsset{}
	for _, a := range rows {
		byID[a.ID] = a
	}
	for _, id := range ids {
		a, ok := byID[id]
		if !ok {
			return fmt.Errorf("aset %s tidak ditemukan", id)
		}
		if !a.InvitationID.Valid || a.InvitationID.Bytes != invitationID {
			return fmt.Errorf("aset %s bukan milik undangan ini", id)
		}
		if a.Status != "ready" {
			return fmt.Errorf("aset %s belum siap (status %s)", id, a.Status)
		}
	}
	return nil
}

// ---------- Status: publish / suspend / unpublish ----------

func (s *Service) invitationURL(slug string) string {
	base := strings.TrimSuffix(s.BaseURL, "/")
	if base == "" {
		return "/i/" + slug
	}
	return base + "/i/" + slug
}

func (s *Service) purgeURLs(urls ...string) {
	if s.Purger == nil {
		return
	}
	if err := s.Purger.Purge(context.Background(), urls); err != nil {
		s.log().Warn("purge cache gagal", slog.Any("error", err), slog.Any("urls", urls))
	}
}

func (s *Service) audit(ctx context.Context, userID *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if s.Audit == nil {
		return
	}
	s.Audit.Log(ctx, audit.Event{
		ActorUserID: userID, Action: action, TargetType: targetType, TargetID: targetID, Metadata: meta,
	})
}
