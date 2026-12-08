// Package render merender snapshot undangan menjadi HTML statis mandiri
// (PRD-v2 §5.6) memakai html/template (auto-escaping kontekstual — Rizky
// security-review-v2 §6: data user TIDAK PERNAH jadi sumber template, teks
// user selalu teks polos). Satu HTML per undangan dibekukan saat publish;
// penyaji publik hanya menyisipkan nama tamu ke titik sisip yang ditandai.
package render

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// Event adalah satu rangkaian acara.
//
// omitempty di semua field string: string kosong ≡ field tidak ada.
// Tanpa ini, json.Marshal(InvitationData) pada Rollback menghasilkan
// "musicUrl":"" / "mapsUrl":"" yang gagal pola ^https:// skema saat
// Publish memvalidasi ulang (QA-EDT-01) — padahal data itu sah saat
// dipublish pertama kali (field opsional yang dihilangkan).
type Event struct {
	Kind    string `json:"kind,omitempty"`
	Date    string `json:"date,omitempty"`
	Time    string `json:"time,omitempty"`
	Venue   string `json:"venue,omitempty"`
	Address string `json:"address,omitempty"`
	MapsURL string `json:"mapsUrl,omitempty"`
}

// Account adalah satu rekening amplop digital.
type Account struct {
	Bank   string `json:"bank"`
	Holder string `json:"holder"`
	Number string `json:"number"`
}

// Localized adalah string per-bahasa (EN) — dipakai bila lang=en dan paket
// mengizinkan dual_language.
type Localized struct {
	Quote       string `json:"quote,omitempty"`
	ClosingText string `json:"closingText,omitempty"`
}

// InvitationData adalah data faktual undangan (tervalidasi JSON Schema
// sebelum disimpan).
//
// omitempty: string kosong ≡ field tidak ada (lihat komentar Event —
// QA-EDT-01). Field yang wajib bila ada (brideName dst.) tetap dijaga
// skema lewat minLength saat PUT; struct ini tidak pernah dipakai untuk
// memvalidasi input klien, hanya untuk marshal ulang data tersimpan.
type InvitationData struct {
	BrideName     string     `json:"brideName,omitempty"`
	BrideFullName string     `json:"brideFullName,omitempty"`
	BrideParents  string     `json:"brideParents,omitempty"`
	GroomName     string     `json:"groomName,omitempty"`
	GroomFullName string     `json:"groomFullName,omitempty"`
	GroomParents  string     `json:"groomParents,omitempty"`
	Quote         string     `json:"quote,omitempty"`
	QuoteSource   string     `json:"quoteSource,omitempty"`
	ClosingText   string     `json:"closingText,omitempty"`
	MusicURL      string     `json:"musicUrl,omitempty"`
	MotionPreset  string     `json:"motionPreset,omitempty"`
	ThemeSlug     string     `json:"themeSlug,omitempty"`
	Events        []Event    `json:"events,omitempty"`
	Accounts      []Account  `json:"accounts,omitempty"`
	En            *Localized `json:"en,omitempty"`
}

// Section adalah satu block undangan terurut.
type Section struct {
	Type    string         `json:"type"`
	Variant string         `json:"variant"`
	Enabled bool           `json:"enabled"`
	Config  map[string]any `json:"config"`
}

// AssetView adalah satu aset media siap tayang yang dirujuk section.
type AssetView struct {
	StorageKey  string `json:"storage_key"`
	Kind        string `json:"kind"`
	ContentType string `json:"content_type"`
}

// Snapshot adalah isi lengkap satu versi publish: data + sections + tema.
// Disimpan sebagai JSON di invitation_versions.snapshot dan dirender menjadi
// satu HTML mandiri.
type Snapshot struct {
	InvitationID uuid.UUID            `json:"invitation_id"`
	Slug         string               `json:"slug"`
	Version      int                  `json:"version"`
	Title        string               `json:"title"`
	ThemeSlug    string               `json:"theme_slug"`
	Token        validate.DesignToken `json:"token"`
	Data         InvitationData       `json:"data"`
	Sections     []Section            `json:"sections"`
	// Assets memetakan asset UUID -> aset siap tayang (hanya aset ready
	// milik undangan ini). Renderer memakai peta ini, bukan ID mentah.
	Assets map[string]AssetView `json:"assets,omitempty"`
	// VariantKey adalah kunci varian segmen (Split Invitation) bila
	// snapshot ini milik varian; kosong untuk snapshot basis. Dipakai
	// renderer untuk menunjuk OG image per varian (?v=).
	VariantKey string `json:"variant_key,omitempty"`
	// Lang adalah bahasa render ("id" default; "en" bila dual_language).
	Lang string `json:"lang,omitempty"`
	// BaseURL adalah URL publik absolut (untuk OG/canonical). Boleh kosong
	// di render pratinjau — tautan relatif dipakai di dalam halaman.
	BaseURL string `json:"base_url,omitempty"`
}

// PrimaryEvent mengembalikan acara pertama (akad) untuk countdown & OG.
func (s *Snapshot) PrimaryEvent() *Event {
	for i := range s.Data.Events {
		if s.Data.Events[i].Kind == "akad" {
			return &s.Data.Events[i]
		}
	}
	if len(s.Data.Events) > 0 {
		return &s.Data.Events[0]
	}
	return nil
}

// EventDateISO mengembalikan tanggal acara utama sebagai ISO (untuk
// countdown & kalender). Kosong bila tidak ada tanggal.
func (s *Snapshot) EventDateISO() string {
	ev := s.PrimaryEvent()
	if ev == nil || ev.Date == "" {
		return ""
	}
	t := ev.Date
	if ev.Time != "" {
		t += "T" + ev.Time + ":00+07:00"
	}
	return t
}

// CoupleNames mengembalikan "Bride & Groom" untuk judul/OG.
func (s *Snapshot) CoupleNames() string {
	b, g := strings.TrimSpace(s.Data.BrideName), strings.TrimSpace(s.Data.GroomName)
	switch {
	case b != "" && g != "":
		return b + " & " + g
	case b != "":
		return b
	case g != "":
		return g
	default:
		return "Undangan Pernikahan"
	}
}

// MotionPreset mengembalikan preset gerak yang berlaku (default lembut).
func (s *Snapshot) MotionPreset() string {
	switch s.Data.MotionPreset {
	case "hening", "lembut", "semarak":
		return s.Data.MotionPreset
	default:
		return "lembut"
	}
}

// ParseInvitationData mengurai JSON invitation_data (sudah tervalidasi saat
// simpan) menjadi struct.
func ParseInvitationData(raw []byte) (InvitationData, error) {
	var d InvitationData
	if len(raw) == 0 {
		return d, nil
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, fmt.Errorf("data undangan bukan JSON valid: %w", err)
	}
	return d, nil
}

// ParseSnapshot mengurai JSON snapshot versi publish.
func ParseSnapshot(raw []byte) (*Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("snapshot bukan JSON valid: %w", err)
	}
	return &s, nil
}

// MarshalSnapshot mengembalikan JSON snapshot (untuk disimpan ke DB).
func (s *Snapshot) MarshalSnapshot() ([]byte, error) {
	return json.Marshal(s)
}

// DateLong memformat tanggal YYYY-MM-DD menjadi "20 Juni 2027" (id).
func DateLong(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())], t.Year())
}
