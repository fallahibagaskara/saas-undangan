package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// ---------- Impor tamu dari CSV ----------
//
// Format berkas: kolom nama, telepon (opsional), grup (opsional),
// varian (opsional — KUNCI varian segmen, mis. "keluarga"; kosong =
// basis). Baris pertama boleh berupa header (nama/telepon/grup/varian
// dalam BI/EN — dipetakan per nama kolom); tanpa header, urutan posisi
// dipakai (kolom ke-4 = varian). Baris yang menyebut kunci varian tak
// dikenal dilaporkan GAGAL per baris seperti kegagalan validasi lain —
// tamunya tidak dibuat, baris lain tetap masuk.
// Aturan anti-duplikat sama seperti RSVP: nama ternormalisasi
// (validate.NormalizeName) — duplikat terhadap tamu yang sudah ada DAN
// duplikat di dalam berkas yang sama dilewati dan dilaporkan, bukan
// menggagalkan seluruh impor. Baris tidak valid dilaporkan per baris;
// baris valid tetap masuk (impor parsial yang transparan).

// MaxImportRows adalah batas baris data per impor.
const MaxImportRows = 1000

// GuestImportRow adalah satu baris data hasil parse yang lolos validasi.
type GuestImportRow struct {
	Row   int // nomor baris di berkas (1 = baris pertama berkas)
	Name  string
	Phone string
	Group string
	// VariantKey adalah kunci varian segmen dari kolom `varian` (boleh
	// kosong = tamu basis). Keberadaannya diperiksa ImportGuests terhadap
	// varian undangan ini — kunci tak dikenal menjadi kegagalan per baris.
	VariantKey string
}

// GuestImportFailure adalah satu baris yang gagal (parse/validasi/duplikat).
type GuestImportFailure struct {
	Row    int    `json:"row"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

// GuestImportResult adalah laporan hasil impor untuk dashboard.
type GuestImportResult struct {
	TotalRows  int                  `json:"total_rows"`
	Created    int                  `json:"created"`
	Duplicates []GuestImportFailure `json:"duplicates"`
	Failed     []GuestImportFailure `json:"failed"`
}

var importNameHeaders = map[string]bool{
	"nama": true, "name": true, "namatamu": true, "guestname": true,
}
var importPhoneHeaders = map[string]bool{
	"telepon": true, "phone": true, "wa": true, "whatsapp": true,
	"nohp": true, "nomorhp": true, "nomorwa": true, "nomorwhatsapp": true,
	"hp": true, "notelp": true, "notelepon": true,
}
var importGroupHeaders = map[string]bool{
	"grup": true, "group": true, "kelompok": true, "kategori": true,
}
var importVariantHeaders = map[string]bool{
	"varian": true, "variant": true, "variantkey": true, "kuncivarian": true, "segmen": true, "segment": true,
}

func normalizeHeaderCell(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "_", "")
	s = strings.ReplaceAll(s, ".", "")
	return s
}

// ParseGuestCSV mem-parse isi CSV menjadi baris tamu tervalidasi + daftar
// kegagalan per baris. Fungsi murni (tanpa DB) agar mudah diuji.
func ParseGuestCSV(content string) ([]GuestImportRow, []GuestImportFailure, error) {
	content = strings.TrimPrefix(content, "\ufeff") // BOM UTF-8 dari Excel
	if strings.TrimSpace(content) == "" {
		return nil, nil, fmt.Errorf("berkas kosong")
	}
	r := csv.NewReader(strings.NewReader(content))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	// Baca satu per satu agar nomor baris laporan = nomor baris fisik di
	// berkas (FieldPos), bukan indeks record — baris kosong yang dilompati
	// pembaca CSV tidak menggeser penomoran.
	var records [][]string
	var recordLines []int
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("berkas CSV tidak valid: %v", err)
		}
		line := len(records) + 1
		if len(rec) > 0 {
			if posLine, _ := r.FieldPos(0); posLine > 0 {
				line = posLine
			}
		}
		records = append(records, rec)
		recordLines = append(recordLines, line)
	}
	// Peta kolom: default posisi (0=nama, 1=telepon, 2=grup, 3=varian).
	nameCol, phoneCol, groupCol, variantCol := 0, 1, 2, 3
	startIdx := 0
	if len(records) > 0 {
		header := make([]string, len(records[0]))
		for i, c := range records[0] {
			header[i] = normalizeHeaderCell(c)
		}
		nameIdx := -1
		for i, h := range header {
			if importNameHeaders[h] {
				nameIdx = i
				break
			}
		}
		if nameIdx >= 0 {
			// Baris pertama adalah header — petakan kolom per nama.
			nameCol, phoneCol, groupCol, variantCol = nameIdx, -1, -1, -1
			for i, h := range header {
				switch {
				case importPhoneHeaders[h]:
					phoneCol = i
				case importGroupHeaders[h]:
					groupCol = i
				case importVariantHeaders[h]:
					variantCol = i
				}
			}
			startIdx = 1
		}
	}
	cell := func(rec []string, col int) string {
		if col < 0 || col >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[col])
	}
	var rows []GuestImportRow
	var failures []GuestImportFailure
	for i := startIdx; i < len(records); i++ {
		rec := records[i]
		rowNo := recordLines[i]
		name := cell(rec, nameCol)
		phone := cell(rec, phoneCol)
		group := cell(rec, groupCol)
		variantKey := cell(rec, variantCol)
		if name == "" && phone == "" && group == "" && variantKey == "" {
			continue // baris kosong: lewati diam-diam
		}
		switch {
		case name == "":
			failures = append(failures, GuestImportFailure{Row: rowNo, Reason: "nama kosong"})
		case len(name) > 120:
			failures = append(failures, GuestImportFailure{Row: rowNo, Name: name, Reason: "nama lebih dari 120 karakter"})
		case len(phone) > 30:
			failures = append(failures, GuestImportFailure{Row: rowNo, Name: name, Reason: "nomor telepon lebih dari 30 karakter"})
		case len(group) > 60:
			failures = append(failures, GuestImportFailure{Row: rowNo, Name: name, Reason: "grup lebih dari 60 karakter"})
		case len(variantKey) > 30:
			failures = append(failures, GuestImportFailure{Row: rowNo, Name: name, Reason: "kunci varian lebih dari 30 karakter"})
		default:
			rows = append(rows, GuestImportRow{Row: rowNo, Name: name, Phone: phone, Group: group, VariantKey: variantKey})
		}
	}
	return rows, failures, nil
}

// ImportGuests mengimpor tamu dari isi CSV dalam satu transaksi tenant:
// baris valid dibuat (dengan token undangan ter-hash seperti CreateGuest —
// token mentah tidak ditampilkan; owner mengambil tautan lewat fitur
// "Tautan baru"), duplikat dilewati dan dilaporkan.
func (s *Service) ImportGuests(ctx context.Context, userID, invitationID uuid.UUID, content string) (*GuestImportResult, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	rows, failures, err := ParseGuestCSV(content)
	if err != nil {
		return nil, err
	}
	result := &GuestImportResult{
		TotalRows:  len(rows) + len(failures),
		Duplicates: []GuestImportFailure{},
		Failed:     failures,
	}
	if result.TotalRows == 0 {
		return nil, fmt.Errorf("tidak ada baris data di berkas")
	}
	if result.TotalRows > MaxImportRows {
		return nil, fmt.Errorf("berkas berisi %d baris data — maksimal %d per impor", result.TotalRows, MaxImportRows)
	}
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		existing, err := q.ListGuestNormalizedNames(ctx, invitationID)
		if err != nil {
			return err
		}
		existingSet := make(map[string]bool, len(existing))
		for _, n := range existing {
			existingSet[n] = true
		}
		// Peta kunci varian -> ID untuk kolom `varian`. Dimuat sekali;
		// baris yang menyebut kunci tak dikenal GAGAL per baris (sama
		// seperti kegagalan validasi lain) dan tamunya tidak dibuat —
		// diperiksa SEBELUM logika duplikat agar nama itu tidak memblokir
		// baris valid lain dengan nama sama di berkas yang sama.
		variantByKey := map[string]uuid.UUID{}
		if vrows, err := q.ListInvitationVariants(ctx, invitationID); err == nil {
			for _, v := range vrows {
				variantByKey[v.Key] = v.ID
			}
		} else {
			return err
		}
		fileSet := make(map[string]bool, len(rows))
		for _, row := range rows {
			var variantID pgtype.UUID
			if row.VariantKey != "" {
				vid, ok := variantByKey[row.VariantKey]
				if !ok {
					result.Failed = append(result.Failed, GuestImportFailure{
						Row: row.Row, Name: row.Name,
						Reason: fmt.Sprintf("kunci varian %q tidak dikenal", row.VariantKey),
					})
					continue
				}
				variantID = pgtype.UUID{Bytes: vid, Valid: true}
			}
			norm := validate.NormalizeName(row.Name)
			if fileSet[norm] {
				result.Duplicates = append(result.Duplicates, GuestImportFailure{
					Row: row.Row, Name: row.Name, Reason: "duplikat di berkas yang sama",
				})
				continue
			}
			if existingSet[norm] {
				result.Duplicates = append(result.Duplicates, GuestImportFailure{
					Row: row.Row, Name: row.Name, Reason: "nama sudah terdaftar di undangan ini",
				})
				continue
			}
			fileSet[norm] = true
			var token [16]byte
			if _, err := rand.Read(token[:]); err != nil {
				return fmt.Errorf("gagal membuat token: %w", err)
			}
			sum := sha256.Sum256([]byte(hex.EncodeToString(token[:])))
			tokenHash := hex.EncodeToString(sum[:])
			var phonePtr *string
			if row.Phone != "" {
				phonePtr = &row.Phone
			}
			if _, err := q.CreateGuest(ctx, sqlc.CreateGuestParams{
				InvitationID:   invitationID,
				Name:           row.Name,
				NormalizedName: norm,
				PhoneE164:      phonePtr,
				GroupLabel:     row.Group,
				TokenHash:      &tokenHash,
				VariantID:      variantID,
			}); err != nil {
				return err
			}
			result.Created++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Kegagalan kunci varian ditemukan di dalam transaksi (sesudah
	// kegagalan parse) — urutkan ulang laporan per nomor baris.
	sort.SliceStable(result.Failed, func(i, j int) bool { return result.Failed[i].Row < result.Failed[j].Row })
	s.audit(ctx, &userID, "guest.imported", "invitation", invitationID.String(), map[string]any{
		"created": result.Created, "duplicates": len(result.Duplicates), "failed": len(result.Failed),
	})
	return result, nil
}

// ---------- Handler impor tamu ----------

type importGuestsInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Content  string `json:"content" required:"true"`
		Filename string `json:"filename,omitempty" maxLength:"200"`
	} `json:"body"`
}

type importGuestsOutput struct {
	Body GuestImportResult `json:"body"`
}

func (h *handlers) importGuests(ctx context.Context, in *importGuestsInput) (*importGuestsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	result, err := h.svc.ImportGuests(ctx, userID, id, in.Body.Content)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &importGuestsOutput{Body: *result}, nil
}
