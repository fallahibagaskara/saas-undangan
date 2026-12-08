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
// Yang SUDAH selesai:
//   - CRUD varian + section per varian (validasi skema/kuota/aset yang
//     sama persis dengan section basis — validateSectionList dipakai ulang).
//   - Penetapan varian per tamu (endpoint khusus + kolom `varian` pada
//     impor CSV).
//   - Pratinjau varian di editor (renderer yang sama, tanpa menyimpan).
//   - Publish merender snapshot HTML per varian ke
//     invitations/{id}/v{versi}-{key}.html dan penyaji publik
//     menyajikannya untuk tamu bertoken yang ditetapkan ke varian itu.
//   - Data teks inti PER VARIAN (migrasi 00018): varian menyimpan
//     timpaan (data_override) atas subset teks invitation_data — nama
//     mempelai, orang tua, kutipan, teks penutup, blok en — yang
//     digabung di atas data basis saat snapshot varian dirakit. Basis
//     tidak pernah diubah operasi varian; varian tanpa timpaan memakai
//     data basis apa adanya. Field struktural (events, accounts,
//     themeSlug, motionPreset, musicUrl) tetap bersama untuk semua
//     segmen — batasan yang disengaja, lihat docs/backlog.md.
//   - OG image PER VARIAN: publish merender OG dari snapshot varian ke
//     invitations/{id}/v{versi}-{key}-og.png; HTML varian menunjuk
//     /i/{slug}/og.png?v={key} dan penyaji publik melayani berkas itu.
// Yang MASIH menjadi batasan yang disengaja (docs/backlog.md):
//   - Rollback versi hanya memulihkan BASIS; section + timpaan data
//     varian tidak ikut ter-versioning (invitation_versions hanya
//     menyimpan snapshot basis) — varian selalu dirender dari keadaan
//     terkininya pada publish berikutnya, termasuk publish hasil
//     rollback. Memulihkannya butuh skema versioning per varian baru;
//     tidak dipaksakan agar riwayat basis tidak rusak.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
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

// variantSnapshotJSONKey adalah kunci storage snapshot JSON varian versi n
// (dipakai data publik + fallback render OG per varian).
func variantSnapshotJSONKey(invitationID uuid.UUID, version int, key string) string {
	return fmt.Sprintf("invitations/%s/v%d-%s.json", invitationID.String(), version, key)
}

// variantOGKey adalah kunci storage OG image varian versi n.
func variantOGKey(invitationID uuid.UUID, version int, key string) string {
	return fmt.Sprintf("invitations/%s/v%d-%s-og.png", invitationID.String(), version, key)
}

// ---------- Timpaan data teks per varian (migrasi 00018) ----------

// variantDataTextFields adalah field invitation_data yang BOLEH ditimpa
// varian: teks inti yang tampil di cover, section mempelai, dan penutup —
// yang paling sering dibedakan per segmen (mis. sapaan keluarga memakai
// nama lengkap + orang tua, segmen teman cukup nama panggilan). Field di
// luar daftar ini (events, accounts, themeSlug, motionPreset, musicUrl)
// ditolak: fakta acara & tampilan tetap satu untuk semua segmen.
var variantDataTextFields = map[string]bool{
	"brideName": true, "brideFullName": true, "brideParents": true,
	"groomName": true, "groomFullName": true, "groomParents": true,
	"quote": true, "quoteSource": true, "closingText": true,
}

// NormalizeVariantDataOverride memvalidasi bentuk timpaan mentah dari
// klien dan mengembalikannya dalam bentuk kanonis: hanya field teks yang
// diizinkan, semua nilai string, string kosong DIBUANG (kosong ≡ tidak
// menimpa — varian memakai nilai basis), blok en hanya boleh berisi
// quote/closingText. Selain itu ditolak dengan pesan jelas (bukan diam-
// diam disimpan sebagian).
func NormalizeVariantDataOverride(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return json.RawMessage("{}"), nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return nil, fmt.Errorf("timpaan data varian harus objek JSON: %w", err)
	}
	out := map[string]any{}
	for k, v := range m {
		if k == "en" {
			var en map[string]json.RawMessage
			if err := json.Unmarshal(v, &en); err != nil {
				return nil, fmt.Errorf("timpaan data varian: blok en harus objek")
			}
			enOut := map[string]any{}
			for ek, ev := range en {
				if ek != "quote" && ek != "closingText" {
					return nil, fmt.Errorf("timpaan data varian: field en.%s di luar daftar teks inti varian", ek)
				}
				var s string
				if err := json.Unmarshal(ev, &s); err != nil {
					return nil, fmt.Errorf("timpaan data varian: en.%s harus teks", ek)
				}
				if s != "" {
					enOut[ek] = s
				}
			}
			if len(enOut) > 0 {
				out["en"] = enOut
			}
			continue
		}
		if !variantDataTextFields[k] {
			return nil, fmt.Errorf("timpaan data varian: field %q di luar daftar teks inti varian (hanya nama mempelai/orang tua/kutipan/penutup)", k)
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return nil, fmt.Errorf("timpaan data varian: field %q harus teks", k)
		}
		if s != "" {
			out[k] = s
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

// MergeVariantDataOverride menggabungkan timpaan kanonis DI ATAS data
// basis dan mengembalikan JSON gabungan. Basis tidak diubah (fungsi
// murni); blok en digabung per sub-field. Timpaan kosong mengembalikan
// data basis apa adanya.
func MergeVariantDataOverride(baseRaw, overrideRaw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(overrideRaw)) == 0 || string(bytes.TrimSpace(overrideRaw)) == "{}" || string(bytes.TrimSpace(overrideRaw)) == "null" {
		return baseRaw, nil
	}
	base := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(baseRaw)) > 0 {
		if err := json.Unmarshal(baseRaw, &base); err != nil {
			return nil, fmt.Errorf("data undangan basis bukan JSON valid: %w", err)
		}
	}
	var override map[string]json.RawMessage
	if err := json.Unmarshal(overrideRaw, &override); err != nil {
		return nil, fmt.Errorf("timpaan data varian bukan JSON valid: %w", err)
	}
	for k, v := range override {
		if k == "en" {
			en := map[string]json.RawMessage{}
			if existing, ok := base["en"]; ok {
				_ = json.Unmarshal(existing, &en)
			}
			var enOverride map[string]json.RawMessage
			if err := json.Unmarshal(v, &enOverride); err != nil {
				return nil, fmt.Errorf("timpaan data varian: blok en tidak valid: %w", err)
			}
			for ek, ev := range enOverride {
				en[ek] = ev
			}
			b, err := json.Marshal(en)
			if err != nil {
				return nil, err
			}
			base["en"] = b
			continue
		}
		base[k] = v
	}
	return json.Marshal(base)
}

// GetVariantData mengambil timpaan data teks milik satu varian ({} bila
// varian belum menimpa apa pun — artinya ia memakai data basis).
func (s *Service) GetVariantData(ctx context.Context, userID, invitationID, variantID uuid.UUID) (json.RawMessage, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var raw []byte
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		v, err := s.getVariantOwned(ctx, q, invitationID, variantID)
		if err != nil {
			return err
		}
		raw = v.DataOverride
		return nil
	})
	if err != nil {
		return nil, err
	}
	canonical, err := NormalizeVariantDataOverride(json.RawMessage(raw))
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

// UpdateVariantData MENGGANTI seluruh timpaan data teks satu varian
// (semantik PUT yang sama seperti section). invitation_data basis TIDAK
// pernah ditulis di sini. Hasil gabungan timpaan+basis divalidasi penuh
// dengan skema invitation-data sebelum disimpan, jadi publish tidak
// pernah menemukan data varian yang tidak lolos skema. Blok en dibuang
// diam-diam bila paket tidak mendukung dual_language — perilaku yang
// sama persis dengan UpdateData basis.
func (s *Service) UpdateVariantData(ctx context.Context, userID, invitationID, variantID uuid.UUID, raw json.RawMessage) (json.RawMessage, error) {
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	canonical, err := NormalizeVariantDataOverride(raw)
	if err != nil {
		return nil, err
	}
	baseRaw, err := s.GetData(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	// Dual bahasa: cerminkan aturan UpdateData basis.
	if strings.Contains(string(canonical), `"en"`) && inv.PackageID.Valid {
		dual, err := s.packageDualLanguage(ctx, userID, inv.PackageID.Bytes)
		if err != nil {
			return nil, err
		}
		if !dual {
			var m map[string]json.RawMessage
			if err := json.Unmarshal(canonical, &m); err == nil {
				delete(m, "en")
				b, _ := json.Marshal(m)
				canonical = b
			}
		}
	}
	merged, err := MergeVariantDataOverride(baseRaw, canonical)
	if err != nil {
		return nil, err
	}
	if err := validate.ValidateInvitationData(merged); err != nil {
		return nil, fmt.Errorf("gabungan data basis + timpaan varian tidak valid: %w", err)
	}
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := s.getVariantOwned(ctx, q, invitationID, variantID); err != nil {
			return err
		}
		_, err := q.UpdateInvitationVariantDataOverride(ctx, sqlc.UpdateInvitationVariantDataOverrideParams{
			ID: variantID, DataOverride: canonical,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "invitation.variant_data_updated", "invitation_variant", variantID.String(), map[string]any{"invitation_id": invitationID.String()})
	return canonical, nil
}

// packageDualLanguage melaporkan apakah paket mendukung dual_language.
func (s *Service) packageDualLanguage(ctx context.Context, userID, packageID uuid.UUID) (bool, error) {
	var dual bool
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		pkg, err := q.GetPackageByID(ctx, packageID)
		if err != nil {
			return err
		}
		dual = media.ParseLimits(pkg.Limits).DualLanguage
		return nil
	})
	return dual, err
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

// buildVariantSnapshot merakit snapshot dari data undangan basis yang
// DITIMPA data teks milik varian (bila ada) + section milik varian
// (bukan basis). Data basis di DB tidak pernah diubah jalur ini.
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
	// Timpaan data teks varian digabung di atas data basis; hasil
	// gabungan divalidasi penuh oleh assembleSnapshot seperti data basis.
	effectiveRaw, err := MergeVariantDataOverride(dataRaw, variant.DataOverride)
	if err != nil {
		return nil, err
	}
	snap, err := s.assembleSnapshot(ctx, inv, effectiveRaw, sections)
	if err != nil {
		return nil, err
	}
	snap.VariantKey = variant.Key
	return snap, nil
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
		html, htmlBytes, _, err := s.Renderer.RenderHTML(snap)
		if err != nil {
			return nil, fmt.Errorf("varian %s: %w", v.Key, err)
		}
		if err := checkSnapshotBudget("snapshot HTML", htmlBytes); err != nil {
			return nil, fmt.Errorf("varian %s: %w", v.Key, err)
		}
		key := variantSnapshotKey(inv.ID, version, v.Key)
		if err := s.Storage.Put(ctx, key, strings.NewReader(html), "text/html; charset=utf-8"); err != nil {
			return nil, fmt.Errorf("simpan snapshot varian %s: %w", v.Key, err)
		}
		// Snapshot JSON varian (untuk data publik per tamu + fallback OG)
		// dan OG image per varian — keduanya dari snapshot yang sama
		// persis dengan HTML di atas, dibekukan untuk versi ini.
		snapBytes, err := snap.MarshalSnapshot()
		if err != nil {
			return nil, fmt.Errorf("varian %s: %w", v.Key, err)
		}
		if err := s.Storage.Put(ctx, variantSnapshotJSONKey(inv.ID, version, v.Key), bytes.NewReader(snapBytes), "application/json"); err != nil {
			return nil, fmt.Errorf("simpan snapshot JSON varian %s: %w", v.Key, err)
		}
		variantOG, err := render.RenderOG(snap)
		if err != nil {
			return nil, fmt.Errorf("OG varian %s: %w", v.Key, err)
		}
		if err := s.Storage.Put(ctx, variantOGKey(inv.ID, version, v.Key), bytes.NewReader(variantOG), "image/png"); err != nil {
			return nil, fmt.Errorf("simpan OG varian %s: %w", v.Key, err)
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
// storage. Tidak ada fallback render ulang dari keadaan draft terkini
// (itu akan membocorkan perubahan yang belum dipublish) — pemanggil
// jatuh ke snapshot basis bila ini gagal.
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

// LoadVariantSnapshot mengambil snapshot JSON varian versi aktif dari
// storage (dibekukan saat publish bersama HTML-nya). Dipakai data publik
// agar nama/teks yang dilihat aplikasi tamu sama dengan halaman varian.
func (s *Service) LoadVariantSnapshot(ctx context.Context, inv sqlc.Invitation, variantKey string) (*render.Snapshot, error) {
	if s.Storage == nil || inv.CurrentVersion <= 0 {
		return nil, fmt.Errorf("snapshot varian tidak tersedia")
	}
	if err := ValidateVariantKey(variantKey); err != nil {
		return nil, err
	}
	rc, _, err := s.Storage.Get(ctx, variantSnapshotJSONKey(inv.ID, int(inv.CurrentVersion), variantKey))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	snap, err := render.ParseSnapshot(b)
	if err != nil {
		return nil, err
	}
	snap.BaseURL = s.BaseURL
	return snap, nil
}

// LoadVariantOGBytes mengambil PNG OG varian versi aktif. Fallback
// berlapis yang aman: render ulang dari snapshot JSON varian VERSI YANG
// SAMA (bukan dari draft terkini), lalu OG basis sebagai jalan terakhir —
// tidak pernah 404 selama OG basis ada.
func (s *Service) LoadVariantOGBytes(ctx context.Context, inv sqlc.Invitation, variantKey string) ([]byte, error) {
	if err := ValidateVariantKey(variantKey); err != nil {
		return s.LoadOGBytes(ctx, inv)
	}
	if s.Storage != nil && inv.CurrentVersion > 0 {
		rc, _, err := s.Storage.Get(ctx, variantOGKey(inv.ID, int(inv.CurrentVersion), variantKey))
		if err == nil {
			b, rerr := io.ReadAll(rc)
			_ = rc.Close()
			if rerr == nil {
				return b, nil
			}
		}
	}
	if snap, err := s.LoadVariantSnapshot(ctx, inv, variantKey); err == nil {
		if b, err := render.RenderOG(snap); err == nil {
			return b, nil
		}
	}
	return s.LoadOGBytes(ctx, inv)
}
