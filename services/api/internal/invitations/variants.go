package invitations

// Split Invitation — varian segmen undangan (migrasi 00017, fondasi).
//
// Model: satu undangan punya beberapa varian (mis. "keluarga" vs "teman")
// yang masing-masing menyimpan salinan section PENUH sendiri
// (invitation_variant_sections). Section basis (invitation_sections)
// tidak pernah diubah oleh operasi varian. Tamu ditetapkan ke satu
// varian lewat guests.variant_id; tautan personal tamu adalah jalur
// masuk segmen — penyaji publik menyajikan snapshot varian tamu itu.
//
// Yang SUDAH selesai di fondasi ini:
//   - CRUD varian + section per varian (validasi skema/kuota/aset yang
//     sama persis dengan section basis — validateSectionList dipakai ulang).
//   - Penetapan varian per tamu (endpoint khusus; impor CSV belum membawa
//     kolom varian — penetapan massal per grup adalah pekerjaan lanjutan).
//   - Pratinjau varian di editor (renderer yang sama, tanpa menyimpan).
//   - Publish merender snapshot HTML per varian ke
//     invitations/{id}/v{versi}-{key}.html dan penyaji publik
//     menyajikannya untuk tamu bertoken yang ditetapkan ke varian itu.
// Yang BELUM (dicatat jujur sebagai lanjutan):
//   - Data undangan (invitation_data) masih bersama — varian hanya
//     membedakan SECTION, belum nama acara/teks per segmen.
//   - OG image per varian (OG tetap memakai snapshot basis).
//   - Rollback versi hanya memulihkan basis; section varian tidak ikut
//     ter-versioning (varian selalu dirender dari section terkininya
//     pada publish berikutnya).

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
)

// MaxVariantsPerInvitation membatasi jumlah varian per undangan (fondasi:
// cukup untuk segmentasi keluarga/teman/rekan; mencegah penyalahgunaan
// render massal saat publish).
const MaxVariantsPerInvitation = 10

var variantKeyRe = regexp.MustCompile(`^[a-z0-9-]{2,30}$`)

// ValidateVariantKey memeriksa format kunci varian. "default" dilarang
// karena bertabrakan makna dengan section basis di editor & URL.
func ValidateVariantKey(key string) error {
	if !variantKeyRe.MatchString(key) {
		return fmt.Errorf("kunci varian harus 2-30 karakter huruf kecil/angka/tanda hubung")
	}
	if strings.HasPrefix(key, "-") || strings.HasSuffix(key, "-") || strings.Contains(key, "--") {
		return fmt.Errorf("kunci varian tidak boleh diawali/diakhiri tanda hubung atau mengandung hubung ganda")
	}
	if key == "default" {
		// Kegagalan VALIDASI -> harus terpetakan 400 oleh errStatus.
		// JANGAN pakai frasa "tidak tersedia" di sini: frasa itu dipetakan
		// 404 (untuk sumber daya yang memang tidak ada) — QA-LV-02.
		return fmt.Errorf("kunci varian %q dicadangkan untuk section basis dan tidak boleh dipakai", key)
	}
	return nil
}

// variantSnapshotKey adalah kunci storage snapshot HTML varian versi n.
func variantSnapshotKey(invitationID uuid.UUID, version int, key string) string {
	return fmt.Sprintf("invitations/%s/v%d-%s.html", invitationID.String(), version, key)
}

// ---------- CRUD varian (owner) ----------

// CreateVariant membuat varian baru dan menginisialisasi section-nya
// dengan MENYALIN section basis saat ini (pemilik mengedit salinan itu
// sesudahnya; basis tidak berubah).
func (s *Service) CreateVariant(ctx context.Context, userID, invitationID uuid.UUID, key, name string, isDefault bool) (sqlc.InvitationVariant, error) {
	if err := ValidateVariantKey(key); err != nil {
		return sqlc.InvitationVariant{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return sqlc.InvitationVariant{}, fmt.Errorf("nama varian 1-80 karakter")
	}
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.InvitationVariant{}, err
	}
	var out sqlc.InvitationVariant
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		existing, err := q.ListInvitationVariants(ctx, invitationID)
		if err != nil {
			return err
		}
		if len(existing) >= MaxVariantsPerInvitation {
			return fmt.Errorf("jumlah varian maksimal %d per undangan", MaxVariantsPerInvitation)
		}
		for _, v := range existing {
			if v.Key == key {
				return fmt.Errorf("kunci varian %q sudah dipakai", key)
			}
		}
		if isDefault {
			if _, err := q.ClearDefaultVariant(ctx, sqlc.ClearDefaultVariantParams{
				InvitationID: invitationID, ID: uuid.Nil,
			}); err != nil {
				return err
			}
		}
		v, err := q.CreateInvitationVariant(ctx, sqlc.CreateInvitationVariantParams{
			InvitationID: invitationID, Key: key, Name: name, IsDefault: isDefault,
		})
		if err != nil {
			return err
		}
		// Salin section basis sebagai titik awal varian.
		base, err := q.ListSectionsByInvitation(ctx, invitationID)
		if err != nil {
			return err
		}
		for _, sec := range base {
			if _, err := q.InsertVariantSection(ctx, sqlc.InsertVariantSectionParams{
				VariantID: v.ID, InvitationID: invitationID,
				Type: sec.Type, Variant: sec.Variant, Position: sec.Position,
				IsEnabled: sec.IsEnabled, Config: sec.Config,
			}); err != nil {
				return err
			}
		}
		out = v
		return nil
	})
	if err != nil {
		return sqlc.InvitationVariant{}, err
	}
	s.audit(ctx, &userID, "invitation.variant_created", "invitation_variant", out.ID.String(), map[string]any{"invitation_id": invitationID.String(), "key": key})
	return out, nil
}

// ListVariants mengambil semua varian satu undangan.
func (s *Service) ListVariants(ctx context.Context, userID, invitationID uuid.UUID) ([]sqlc.InvitationVariant, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.InvitationVariant
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListInvitationVariants(ctx, invitationID)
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
		rows = []sqlc.InvitationVariant{}
	}
	return rows, nil
}

// VariantGuestCounts menghitung jumlah tamu yang ditetapkan ke tiap
// varian dalam daftar (untuk field guest_count DTO). Semua hitungan
// berjalan dalam SATU sesi baca tenant dengan query CountGuestsByVariant
// per varian di dalamnya — jumlah varian dibatasi
// MaxVariantsPerInvitation, jadi tidak ada N+1 tak terkendali.
func (s *Service) VariantGuestCounts(ctx context.Context, userID, invitationID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	counts := make(map[uuid.UUID]int64, len(variantIDs))
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		for _, vid := range variantIDs {
			n, err := q.CountGuestsByVariant(ctx, pgtype.UUID{Bytes: vid, Valid: true})
			if err != nil {
				return err
			}
			counts[vid] = n
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// getVariantOwned mengambil varian + memastikan ia milik undangan ini
// (pemanggil sudah memverifikasi kepemilikan undangan lewat s.Get).
func (s *Service) getVariantOwned(ctx context.Context, q *sqlc.Queries, invitationID, variantID uuid.UUID) (sqlc.InvitationVariant, error) {
	v, err := q.GetInvitationVariant(ctx, variantID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return v, fmt.Errorf("varian tidak ditemukan")
		}
		return v, err
	}
	if v.InvitationID != invitationID {
		return v, fmt.Errorf("varian tidak ditemukan")
	}
	return v, nil
}

// UpdateVariant mengubah nama dan/atau penanda default varian.
func (s *Service) UpdateVariant(ctx context.Context, userID, invitationID, variantID uuid.UUID, name string, isDefault bool) (sqlc.InvitationVariant, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return sqlc.InvitationVariant{}, fmt.Errorf("nama varian 1-80 karakter")
	}
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.InvitationVariant{}, err
	}
	var out sqlc.InvitationVariant
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := s.getVariantOwned(ctx, q, invitationID, variantID); err != nil {
			return err
		}
		if isDefault {
			if _, err := q.ClearDefaultVariant(ctx, sqlc.ClearDefaultVariantParams{
				InvitationID: invitationID, ID: variantID,
			}); err != nil {
				return err
			}
		}
		v, err := q.UpdateInvitationVariant(ctx, sqlc.UpdateInvitationVariantParams{
			ID: variantID, Name: name, IsDefault: isDefault,
		})
		if err != nil {
			return err
		}
		out = v
		return nil
	})
	if err != nil {
		return sqlc.InvitationVariant{}, err
	}
	s.audit(ctx, &userID, "invitation.variant_updated", "invitation_variant", variantID.String(), map[string]any{"invitation_id": invitationID.String()})
	return out, nil
}

// DeleteVariant menghapus varian + section-nya (cascade). Tamu yang
// menunjuk varian ini kembali ke basis (FK ON DELETE SET NULL).
func (s *Service) DeleteVariant(ctx context.Context, userID, invitationID, variantID uuid.UUID) error {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return err
	}
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := s.getVariantOwned(ctx, q, invitationID, variantID); err != nil {
			return err
		}
		n, err := q.DeleteInvitationVariant(ctx, sqlc.DeleteInvitationVariantParams{
			ID: variantID, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("varian tidak ditemukan")
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.audit(ctx, &userID, "invitation.variant_deleted", "invitation_variant", variantID.String(), map[string]any{"invitation_id": invitationID.String()})
	return nil
}

// ---------- Section varian ----------

// GetVariantSections mengambil daftar section satu varian (terurut).
func (s *Service) GetVariantSections(ctx context.Context, userID, invitationID, variantID uuid.UUID) ([]sqlc.InvitationVariantSection, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.InvitationVariantSection
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := s.getVariantOwned(ctx, q, invitationID, variantID); err != nil {
			return err
		}
		r, err := q.ListVariantSections(ctx, variantID)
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
		rows = []sqlc.InvitationVariantSection{}
	}
	return rows, nil
}

// ReplaceVariantSections mengganti seluruh section satu varian secara
// atomik, dengan validasi yang sama persis seperti section basis
// (skema per tipe + kuota paket + kepemilikan aset).
func (s *Service) ReplaceVariantSections(ctx context.Context, userID, invitationID, variantID uuid.UUID, sections []SectionInput) ([]sqlc.InvitationVariantSection, error) {
	if len(sections) == 0 || len(sections) > 30 {
		return nil, fmt.Errorf("jumlah section harus 1-30")
	}
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	if err := s.validateSectionList(ctx, userID, inv, sections); err != nil {
		return nil, err
	}
	var out []sqlc.InvitationVariantSection
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := s.getVariantOwned(ctx, q, invitationID, variantID); err != nil {
			return err
		}
		if _, err := q.DeleteVariantSections(ctx, variantID); err != nil {
			return err
		}
		out = make([]sqlc.InvitationVariantSection, 0, len(sections))
		for i, sec := range sections {
			variant := sec.Variant
			if variant == "" {
				variant = "default"
			}
			cfg := sec.Config
			if len(cfg) == 0 {
				cfg = []byte("{}")
			}
			row, err := q.InsertVariantSection(ctx, sqlc.InsertVariantSectionParams{
				VariantID: variantID, InvitationID: invitationID, Type: sec.Type,
				Variant: variant, Position: int32(i), IsEnabled: sec.Enabled, Config: cfg,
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
	s.audit(ctx, &userID, "invitation.variant_sections_updated", "invitation_variant", variantID.String(), map[string]any{"invitation_id": invitationID.String(), "count": len(sections)})
	return out, nil
}

// ---------- Penetapan tamu ----------

// AssignGuestVariant menetapkan tamu ke satu varian (nil = kembali ke
// basis). Varian harus milik undangan yang sama dengan tamu.
func (s *Service) AssignGuestVariant(ctx context.Context, userID, invitationID, guestID uuid.UUID, variantID *uuid.UUID) (sqlc.Guest, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.Guest{}, err
	}
	var out sqlc.Guest
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		g, err := q.GetGuestByID(ctx, guestID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("tamu tidak ditemukan")
			}
			return err
		}
		if g.InvitationID != invitationID {
			return fmt.Errorf("tamu tidak ditemukan")
		}
		var target pgtype.UUID
		if variantID != nil {
			if _, err := s.getVariantOwned(ctx, q, invitationID, *variantID); err != nil {
				return err
			}
			target = pgtype.UUID{Bytes: *variantID, Valid: true}
		}
		n, err := q.SetGuestVariant(ctx, sqlc.SetGuestVariantParams{
			ID: guestID, VariantID: target, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("tamu tidak ditemukan")
		}
		g.VariantID = target
		out = g
		return nil
	})
	if err != nil {
		return sqlc.Guest{}, err
	}
	s.audit(ctx, &userID, "guest.variant_assigned", "guest", guestID.String(), map[string]any{"invitation_id": invitationID.String()})
	return out, nil
}

// ---------- Snapshot & pratinjau varian ----------

// buildVariantSnapshot merakit snapshot dari data undangan bersama +
// section milik varian (bukan basis).
func (s *Service) buildVariantSnapshot(ctx context.Context, inv sqlc.Invitation, variant sqlc.InvitationVariant) (*render.Snapshot, error) {
	var dataRaw []byte
	var vrows []sqlc.InvitationVariantSection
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
		r, err := q.ListVariantSections(ctx, variant.ID)
		if err != nil {
			return err
		}
		vrows = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	sections := make([]sqlc.InvitationSection, 0, len(vrows))
	for _, r := range vrows {
		sections = append(sections, sqlc.InvitationSection{
			ID: r.ID, InvitationID: r.InvitationID, Type: r.Type, Variant: r.Variant,
			Position: r.Position, IsEnabled: r.IsEnabled, Config: r.Config,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	return s.assembleSnapshot(ctx, inv, dataRaw, sections)
}

// BuildVariantSnapshot adalah jalur owner untuk snapshot satu varian.
func (s *Service) BuildVariantSnapshot(ctx context.Context, userID, invitationID, variantID uuid.UUID) (*render.Snapshot, error) {
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	var variant sqlc.InvitationVariant
	err = db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := s.getVariantOwned(ctx, q, invitationID, variantID)
		if err != nil {
			return err
		}
		variant = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.buildVariantSnapshot(ctx, inv, variant)
}

// PreviewVariant merender draft varian menjadi HTML (renderer yang sama
// dengan produksi; tidak menyimpan versi).
func (s *Service) PreviewVariant(ctx context.Context, userID, invitationID, variantID uuid.UUID) (string, int, error) {
	if s.Renderer == nil {
		return "", 0, fmt.Errorf("renderer belum dikonfigurasi")
	}
	snap, err := s.BuildVariantSnapshot(ctx, userID, invitationID, variantID)
	if err != nil {
		return "", 0, err
	}
	html, size, _, err := s.Renderer.RenderHTML(snap)
	if err != nil {
		return "", 0, err
	}
	return html, size, nil
}

// renderVariantSnapshots merender + menyimpan snapshot HTML semua varian
// untuk satu versi publish. Dipanggil Publish SEBELUM transaksi DB:
// kegagalan render varian menggagalkan publish (konsistensi — undangan
// tidak boleh berstatus published dengan halaman segmen yang hilang).
// Mengembalikan daftar varian yang dirender.
func (s *Service) renderVariantSnapshots(ctx context.Context, inv sqlc.Invitation, version int) ([]sqlc.InvitationVariant, error) {
	variants, err := s.ListVariants(ctx, inv.OwnerID, inv.ID)
	if err != nil {
		return nil, err
	}
	for _, v := range variants {
		snap, err := s.buildVariantSnapshot(ctx, inv, v)
		if err != nil {
			return nil, fmt.Errorf("varian %s: %w", v.Key, err)
		}
		snap.Version = version
		html, _, _, err := s.Renderer.RenderHTML(snap)
		if err != nil {
			return nil, fmt.Errorf("varian %s: %w", v.Key, err)
		}
		key := variantSnapshotKey(inv.ID, version, v.Key)
		if err := s.Storage.Put(ctx, key, strings.NewReader(html), "text/html; charset=utf-8"); err != nil {
			return nil, fmt.Errorf("simpan snapshot varian %s: %w", v.Key, err)
		}
	}
	return variants, nil
}

// ---------- Penyajian publik (pool sistem) ----------

// GetVariantSystem mengambil varian berdasarkan ID (pool sistem, untuk
// penyaji publik yang berjalan tanpa konteks tenant).
func (s *Service) GetVariantSystem(ctx context.Context, variantID uuid.UUID) (sqlc.InvitationVariant, error) {
	if s.SystemPool == nil {
		return sqlc.InvitationVariant{}, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	return q.GetInvitationVariant(ctx, variantID)
}

// LoadVariantSnapshotHTML mengambil HTML snapshot varian versi aktif dari
// storage. Tidak ada fallback render ulang (snapshot versi hanya menyimpan
// section basis) — pemanggil jatuh ke snapshot basis bila ini gagal.
func (s *Service) LoadVariantSnapshotHTML(ctx context.Context, inv sqlc.Invitation, variantKey string) (string, error) {
	if s.Storage == nil || inv.CurrentVersion <= 0 {
		return "", fmt.Errorf("snapshot varian tidak tersedia")
	}
	rc, _, err := s.Storage.Get(ctx, variantSnapshotKey(inv.ID, int(inv.CurrentVersion), variantKey))
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
