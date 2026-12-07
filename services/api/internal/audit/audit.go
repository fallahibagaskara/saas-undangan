// Package audit menulis audit log append-only dengan rantai hash (QA-03).
//
// Desain rantai (tabel audit_logs punya kolom prev_hash & entry_hash):
//
//	entry_hash = SHA-256 hex atas gabungan berurutan:
//	  prev_hash \n actor \n action \n target_type \n target_id \n ip \n metadata_json
//	metadata_json adalah JSON KANONIK (CanonicalJSON: kunci objek terurut
//	rekursif, tanpa spasi). Kanonisasi wajib karena kolom metadata bertipe
//	jsonb — Postgres menormalisasi representasi teks JSON, jadi hash atas
//	byte marshal mentah tidak akan pernah cocok saat diverifikasi ulang dari
//	baris tersimpan. Dengan bentuk kanonik, verifikator mendekode metadata
//	tersimpan lalu mengkanonkan ulang untuk memeriksa rantai.
//
// Kepala rantai disimpan di tabel audit_chain_head (satu baris) karena peran
// runtime TIDAK punya hak SELECT ke audit_logs (append-only murni, QA-06):
// penulis membaca hash terakhir dari kepala rantai, bukan dari tabel log.
// Penulisan selalu dalam SATU transaksi: SELECT kepala rantai FOR UPDATE ->
// INSERT polos (tanpa RETURNING — RETURNING butuh hak SELECT, QA-06) ->
// UPDATE kepala rantai. Kunci baris FOR UPDATE membuat rantai tidak bercabang
// di bawah penulis bersamaan.
//
// Kegagalan menulis audit TIDAK menggagalkan request user (ketersediaan),
// tetapi selalu dicatat keras ke log aplikasi agar terlihat di pemantauan.
// Metadata TIDAK PERNAH boleh memuat password, kode OTP, atau token mentah —
// hanya pengenal & konteks non-rahasia.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// Event adalah satu kejadian yang diaudit.
type Event struct {
	ActorUserID *uuid.UUID     // nil untuk kejadian pra-login (mis. login gagal)
	Action      string         // mis. "auth.login.success"
	TargetType  string         // mis. "user", "email", "phone"
	TargetID    string         // pengenal target (id user / email / nomor)
	IP          string         // boleh kosong
	Metadata    map[string]any // konteks non-rahasia saja
}

type Writer struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

func New(pool *pgxpool.Pool, logger *slog.Logger) *Writer {
	return &Writer{pool: pool, logger: logger}
}

// ComputeEntryHash menghitung hash entri dari hash sebelumnya dan isi event.
// Fungsi murni — dipakai penulis dan dapat diverifikasi penguji secara
// independen dari baris audit_logs.
func ComputeEntryHash(prevHash string, ev Event, metadataJSON []byte) string {
	actor := ""
	if ev.ActorUserID != nil {
		actor = ev.ActorUserID.String()
	}
	h := sha256.New()
	for _, part := range []string{prevHash, actor, ev.Action, ev.TargetType, ev.TargetID, ev.IP, string(metadataJSON)} {
		h.Write([]byte(part))
		h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Log menulis satu event. Tidak mengembalikan error ke pemanggil (lihat
// catatan paket); kegagalan dicatat ke log aplikasi.
func (w *Writer) Log(ctx context.Context, ev Event) {
	if w == nil || w.pool == nil {
		return
	}
	if err := w.write(ctx, ev); err != nil && w.logger != nil {
		w.logger.ErrorContext(ctx, "audit: gagal menulis log",
			slog.String("action", ev.Action), slog.Any("error", err))
	}
}

func (w *Writer) write(ctx context.Context, ev Event) error {
	metaJSON := CanonicalJSON(ev.Metadata)

	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)

	prev, err := q.GetAuditChainHead(ctx)
	if err != nil {
		return err
	}
	entry := ComputeEntryHash(prev, ev, metaJSON)

	var actor pgtype.UUID
	if ev.ActorUserID != nil {
		actor = pgtype.UUID{Bytes: *ev.ActorUserID, Valid: true}
	}
	var ip *netip.Addr
	if ev.IP != "" {
		if addr, err := netip.ParseAddr(ev.IP); err == nil {
			ip = &addr
		}
	}
	if err := q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ActorUserID: actor,
		Action:      ev.Action,
		TargetType:  ev.TargetType,
		TargetID:    ev.TargetID,
		Ip:          ip,
		Metadata:    metaJSON,
		PrevHash:    &prev,
		EntryHash:   &entry,
	}); err != nil {
		return err
	}
	if err := q.UpdateAuditChainHead(ctx, entry); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// NormalizeTarget merapikan pengenal target (email) agar konsisten.
func NormalizeTarget(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// CanonicalJSON menghasilkan representasi JSON deterministik dari nilai
// hasil dekode JSON (map[string]any / []any / string / bool / json.Number /
// float64 / nil): kunci objek diurutkan bytewise secara rekursif, tanpa
// spasi. Dua nilai yang sama secara semantik menghasilkan byte yang sama.
func CanonicalJSON(v any) []byte {
	var b strings.Builder
	writeCanonical(&b, v)
	return []byte(b.String())
}

func writeCanonical(b *strings.Builder, v any) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		enc, _ := json.Marshal(t)
		b.Write(enc)
	case json.Number:
		b.WriteString(normalizeNumber(t.String()))
	case float64:
		b.WriteString(normalizeNumber(strconv.FormatFloat(t, 'g', -1, 64)))
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			enc, _ := json.Marshal(k)
			b.Write(enc)
			b.WriteByte(':')
			writeCanonical(b, t[k])
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, el := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, el)
		}
		b.WriteByte(']')
	default:
		// Tipe tak terduga (mis. map dari pemanggil): marshal apa adanya.
		enc, err := json.Marshal(t)
		if err != nil {
			b.WriteString("null")
			return
		}
		b.Write(enc)
	}
}

// normalizeNumber menyamakan bentuk angka (mis. "1e2" -> "100", "1.50" ->
// "1.5") agar kanonisasi stabil lintas dekode jsonb.
func normalizeNumber(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
