// Package blast mengatur WA Blast (PRD-v2 §5.8): pembuatan blast oleh owner,
// antrean pengiriman River per pesan, circuit breaker biaya, STOP/opt-out,
// dan suspensi otomatis tenant bila tingkat gagal melewati ambang.
//
// Batasan yang disengaja di rilis awal (lihat docs/wa-blast-activation.md):
//   - Pengiriman lewat wa.Provider: WA_PROVIDER=meta (Cloud API Meta)
//     untuk nyata, LogStub di dev/staging (tidak mengirim apa pun).
//   - STOP masuk lewat wa_opt_outs (webhook inbound Meta menyusul);
//     sampai saat itu opt-out dicatat owner/support lewat endpoint.
//
// Tautan personal per-tamu (gelombang 1.5, migrasi 00016): pesan blast
// kini memuat tautan personal tamu (/i/<slug>?t=<token tautan>), BUKAN
// lagi URL publik polos. Token tautan adalah kredensial terpisah dari
// token undangan utama tamu — lihat linktoken.go untuk desain lengkapnya
// (hash saja untuk resolusi; mentah terenkripsi AES-256-GCM di recipient;
// kedaluwarsa <= masa aktif undangan; dicabut saat token utama di-reissue).
// Recipient lama (dibuat sebelum fitur ini) dan kegagalan dekripsi jatuh
// kembali ke URL publik — pengiriman tidak pernah gagal karena tautan.
package blast

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

const (
	// DefaultDailyGlobalCap adalah batas kirim harian global (semua tenant)
	// bila env WA_BLAST_DAILY_GLOBAL_CAP tidak diisi. Angka ini pembatas
	// biaya, bukan janji volume — provider nyata punya batasnya sendiri.
	DefaultDailyGlobalCap = 5000
	// MaxSendAttempts adalah percobaan kirim per pesan sebelum dinyatakan
	// gagal final (di dalam service; River me-retry di antaranya).
	MaxSendAttempts = 3
	// SuspendMinFailed / SuspendFailRate adalah ambang suspensi otomatis:
	// blast selesai dengan >=5 gagal DAN tingkat gagal >50% -> tenant
	// ditangguhkan dari pengiriman (PRD-v2 §5.8). Buka suspensi lewat
	// panel admin (sprint Admin) — bukan lewat API customer.
	SuspendMinFailed = 5
	SuspendFailRate  = 0.5
)

var phoneRe = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// Service adalah layanan WA Blast.
type Service struct {
	Pool       *pgxpool.Pool // peran api (tenant)
	SystemPool *pgxpool.Pool // peran worker (River); boleh nil di test unit
	Provider   wa.Provider
	Logger     *slog.Logger
	Audit      *audit.Writer
	BaseURL    string // PUBLIC_BASE_URL untuk tautan undangan
	// Enqueue memasukkan satu job kirim River untuk recipient. WAJIB diisi
	// di proses API (fail-closed bila nil — pesan tidak boleh menggantung
	// 'queued' tanpa job). Diisi main.go dari jobs.NewInsertClient.
	Enqueue func(ctx context.Context, recipientID uuid.UUID) error
	// DailyTenantCapOverride menimpa batas harian per tenant (0 = jumlah
	// kuota paket semua undangan owner). DailyGlobalCap menimpa batas
	// harian global (0 = DefaultDailyGlobalCap).
	DailyTenantCapOverride int64
	DailyGlobalCap         int64
	// LinkKey adalah kunci AES-256 (32 byte) token tautan personal
	// (config.WALinkKeyBytes). Nil = personalisasi tautan nonaktif
	// (pesan memakai URL publik — perilaku sebelum gelombang 1.5; hanya
	// untuk test unit yang membangun Service manual).
	LinkKey []byte
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

func (s *Service) audit(ctx context.Context, userID *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if s.Audit == nil {
		return
	}
	s.Audit.Log(ctx, audit.Event{
		ActorUserID: userID, Action: action, TargetType: targetType, TargetID: targetID, Metadata: meta,
	})
}

func (s *Service) globalCap() int64 {
	if s.DailyGlobalCap > 0 {
		return s.DailyGlobalCap
	}
	return DefaultDailyGlobalCap
}

// ---------- DTO ----------

// BlastDetail adalah blast beserta recipient-nya.
type BlastDetail struct {
	Blast      sqlc.WaBlast            `json:"blast"`
	Recipients []sqlc.WaBlastRecipient `json:"recipients"`
}

// ---------- Pembuatan blast (owner) ----------

// CreateBlast membuat blast + recipient lalu mengantre job kirim per pesan.
// Kuota ditegakkan atomik: baris undangan dikunci FOR UPDATE selama
// transaksi sehingga dua blast bersamaan tidak bisa sama-sama melewati
// batas (PRD-v2 §5.8: uji konkurensi). Tamu tanpa nomor valid / opt-out /
// duplikat nomor TIDAK dibuat sebagai recipient — dihitung skipped dan
// tidak memakan kuota. Bila tamu yang layak melebihi sisa kuota, hanya
// sisa kuota yang dikirim (tamu tertua dulu), sisanya skipped.
func (s *Service) CreateBlast(ctx context.Context, userID, invitationID uuid.UUID, category wa.Category, language string, guestIDs []uuid.UUID) (*BlastDetail, error) {
	if !wa.ValidCategory(string(category)) {
		return nil, fmt.Errorf("kategori blast tidak dikenal: %q", category)
	}
	if language != "id" && language != "en" {
		return nil, fmt.Errorf("bahasa blast harus id/en")
	}
	if s.Enqueue == nil {
		return nil, fmt.Errorf("antrean WA tidak dikonfigurasi")
	}
	tpl, err := wa.TemplateFor(category, language)
	if err != nil {
		return nil, err
	}

	var out *BlastDetail
	var recipientIDs []uuid.UUID
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		inv, err := q.LockInvitationForBlast(ctx, invitationID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("undangan tidak ditemukan")
			}
			return err
		}
		if !inv.PackageID.Valid {
			return fmt.Errorf("undangan tidak memiliki paket")
		}
		pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
		if err != nil {
			return fmt.Errorf("paket tidak ditemukan")
		}
		lim := media.ParseLimits(pkg.Limits)
		quota := int64(0)
		if lim.WABlastQuota != nil {
			quota = *lim.WABlastQuota
		}
		if quota <= 0 {
			return fmt.Errorf("paket tidak memiliki kuota WA Blast")
		}
		if language == "en" && !lim.DualLanguage {
			return fmt.Errorf("paket tidak mendukung bahasa Inggris (butuh dual language)")
		}
		// Suspensi otomatis (PRD-v2 §5.8).
		suspendedAt, err := q.GetUserWASuspended(ctx, userID)
		if err != nil {
			return err
		}
		if suspendedAt != nil {
			return fmt.Errorf("pengiriman WA ditangguhkan untuk akun ini — hubungi support")
		}
		// Circuit breaker harian (biaya): dicek di pembuatan DAN di worker.
		tenantCap := s.DailyTenantCapOverride
		if tenantCap <= 0 {
			tenantCap, err = q.SumQuotasByOwner(ctx, userID)
			if err != nil {
				return err
			}
		}
		sentToday, err := q.CountSentTodayByOwner(ctx, userID)
		if err != nil {
			return err
		}
		if sentToday >= tenantCap {
			return fmt.Errorf("kuota harian WA Blast tercapai untuk akun ini")
		}
		sentGlobal, err := q.CountSentTodayGlobal(ctx)
		if err != nil {
			return err
		}
		if sentGlobal >= s.globalCap() {
			return fmt.Errorf("kuota harian WA Blast global tercapai")
		}
		// Kuota paket per undangan.
		consumed, err := q.CountConsumedQuotaByInvitation(ctx, invitationID)
		if err != nil {
			return err
		}
		remaining := quota - consumed
		if remaining <= 0 {
			return fmt.Errorf("kuota WA Blast habis untuk undangan ini")
		}

		// Tamu sasaran.
		guests, err := s.targetGuests(ctx, q, invitationID, guestIDs)
		if err != nil {
			return err
		}
		sort.Slice(guests, func(i, j int) bool { return guests[i].CreatedAt.Before(guests[j].CreatedAt) })

		seen := map[string]bool{}
		var eligible []sqlc.Guest
		skipped := 0
		for _, g := range guests {
			if g.PhoneE164 == nil || !phoneRe.MatchString(*g.PhoneE164) {
				skipped++
				continue
			}
			phone := *g.PhoneE164
			if seen[phone] {
				skipped++
				continue
			}
			seen[phone] = true
			optedOut, err := q.IsOptedOut(ctx, phone)
			if err != nil {
				return err
			}
			if optedOut {
				skipped++
				continue
			}
			eligible = append(eligible, g)
		}
		if int64(len(eligible)) > remaining {
			skipped += len(eligible) - int(remaining)
			eligible = eligible[:remaining]
		}

		blast, err := q.CreateBlast(ctx, sqlc.CreateBlastParams{
			InvitationID:  invitationID,
			OwnerID:       userID,
			TemplateName:  tpl.Name,
			Category:      string(category),
			Language:      language,
			QuotaReserved: int32(len(eligible)),
			Total:         int32(len(eligible) + skipped),
			SkippedCount:  int32(skipped),
		})
		if err != nil {
			return err
		}
		recipients := make([]sqlc.WaBlastRecipient, 0, len(eligible))
		for _, g := range eligible {
			r, err := q.CreateBlastRecipient(ctx, sqlc.CreateBlastRecipientParams{
				BlastID:   blast.ID,
				GuestID:   uuidToPgtype(g.ID),
				PhoneE164: *g.PhoneE164,
			})
			if err != nil {
				return err
			}
			// Tautan personal (gelombang 1.5): terbitkan token tautan
			// terpisah untuk tamu ini di transaksi yang sama — hash-nya
			// dicatat untuk resolusi, mentahnya terenkripsi di recipient
			// agar worker bisa menyusun tautan saat kirim. Kegagalan di
			// sini menggagalkan seluruh pembuatan blast (fail-closed):
			// lebih baik blast tidak jadi daripada pesan terkirim dengan
			// tautan yang salah/dangkal tanpa sepengetahuan owner.
			if s.LinkKey != nil {
				enc, err := s.issueLinkToken(ctx, q, blast.ID, invitationID, g.ID, r.ID, inv.ExpiresAt)
				if err != nil {
					return err
				}
				r.LinkTokenEnc = &enc
			}
			recipients = append(recipients, r)
			recipientIDs = append(recipientIDs, r.ID)
		}
		if len(recipients) == 0 {
			// Semua tamu terlewat — blast langsung selesai (tidak ada job).
			if _, err := q.FinalizeBlast(ctx, sqlc.FinalizeBlastParams{ID: blast.ID, Status: "done"}); err != nil {
				return err
			}
			blast.Status = "done"
		}
		out = &BlastDetail{Blast: blast, Recipients: recipients}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Enqueue SETELAH commit (worker tidak boleh membaca recipient yang
	// belum ter-commit). Gagal enqueue = recipient ditandai gagal agar
	// tidak menggantung 'queued' tanpa job.
	for _, id := range recipientIDs {
		if err := s.Enqueue(ctx, id); err != nil {
			s.log().ErrorContext(ctx, "blast: gagal mengantre job kirim",
				slog.String("recipient_id", id.String()), slog.Any("error", err))
			if qerr := s.markFailed(ctx, userID, id, "gagal mengantre job kirim"); qerr != nil {
				s.log().ErrorContext(ctx, "blast: gagal menandai recipient gagal-enqueue",
					slog.String("recipient_id", id.String()), slog.Any("error", qerr))
			}
		}
	}
	s.audit(ctx, &userID, "wa.blast_created", "wa_blast", out.Blast.ID.String(), map[string]any{
		"invitation_id": invitationID.String(), "category": string(category),
		"language": language, "total": out.Blast.Total,
		"queued": len(recipientIDs), "skipped": out.Blast.SkippedCount,
	})
	return out, nil
}

// issueLinkToken menerbitkan token tautan personal untuk satu recipient:
// catat hash di guest_link_tokens (resolusi publik) + simpan mentah
// terenkripsi di baris recipient (didekripsi worker saat kirim).
// Mengembalikan ciphertext untuk ditempel ke recipient di memori.
// Dipanggil di dalam transaksi pembuatan blast — q terikat transaksi itu.
func (s *Service) issueLinkToken(ctx context.Context, q *sqlc.Queries, blastID, invitationID, guestID, recipientID uuid.UUID, invitationExpiresAt *time.Time) (string, error) {
	raw, hash, err := newLinkToken()
	if err != nil {
		return "", err
	}
	if _, err := q.CreateGuestLinkToken(ctx, sqlc.CreateGuestLinkTokenParams{
		GuestID:      guestID,
		InvitationID: invitationID,
		BlastID:      uuidToPgtype(blastID),
		TokenHash:    hash,
		ExpiresAt:    linkTokenExpiry(time.Now(), invitationExpiresAt),
	}); err != nil {
		return "", fmt.Errorf("catat token tautan: %w", err)
	}
	enc, err := sealLinkToken(s.LinkKey, raw)
	if err != nil {
		return "", err
	}
	if n, err := q.SetRecipientLinkToken(ctx, sqlc.SetRecipientLinkTokenParams{
		ID: recipientID, LinkTokenEnc: &enc,
	}); err != nil {
		return "", fmt.Errorf("simpan token tautan terenkripsi: %w", err)
	} else if n != 1 {
		return "", fmt.Errorf("recipient %s tidak ditemukan saat menyimpan token tautan", recipientID)
	}
	return enc, nil
}

// targetGuests mengambil tamu sasaran: semua tamu undangan bila guestIDs
// kosong, atau tamu yang disebutkan saja (harus milik undangan ini).
func (s *Service) targetGuests(ctx context.Context, q *sqlc.Queries, invitationID uuid.UUID, guestIDs []uuid.UUID) ([]sqlc.Guest, error) {
	if len(guestIDs) == 0 {
		rows, err := q.ListGuestsByInvitation(ctx, sqlc.ListGuestsByInvitationParams{
			InvitationID: invitationID, Limit: 500, Offset: 0,
		})
		if err != nil {
			return nil, err
		}
		return rows, nil
	}
	seen := map[uuid.UUID]bool{}
	var rows []sqlc.Guest
	for _, id := range guestIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		g, err := q.GetGuestByID(ctx, id)
		if err != nil {
			if err == pgx.ErrNoRows {
				return nil, fmt.Errorf("tamu tidak ditemukan")
			}
			return nil, err
		}
		if g.InvitationID != invitationID {
			return nil, fmt.Errorf("tamu tidak ditemukan")
		}
		rows = append(rows, g)
	}
	return rows, nil
}

// markFailed menandai recipient gagal + menaikkan failed_count blast +
// finalisasi bila sudah tidak ada yang queued. Dipakai jalur API saat
// enqueue gagal (worker punya jalurnya sendiri di SendMessage). Berjalan
// dengan konteks tenant (RLS) karena pool API menolak akses tanpa
// app.user_id.
func (s *Service) markFailed(ctx context.Context, userID, recipientID uuid.UUID, reason string) error {
	var blastID uuid.UUID
	var suspended *sqlc.WaBlast
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		rec, err := q.GetBlastRecipient(ctx, recipientID)
		if err != nil {
			return err
		}
		if rec.Status != "queued" {
			blastID = rec.BlastID
			return nil
		}
		if _, err := q.MarkRecipientFailed(ctx, sqlc.MarkRecipientFailedParams{ID: recipientID, Error: &reason}); err != nil {
			return err
		}
		if _, err := q.UpdateBlastCounts(ctx, sqlc.UpdateBlastCountsParams{ID: rec.BlastID, SentCount: 0, FailedCount: 1}); err != nil {
			return err
		}
		blastID = rec.BlastID
		final, err := s.finalizeTx(ctx, q, rec.BlastID)
		if err != nil {
			return err
		}
		if final != nil && s.meetsSuspendThreshold(final) {
			// users tanpa RLS; peran api punya DML penuh — suspensi bisa
			// ditulis dalam transaksi tenant yang sama.
			if _, err := q.SetUserWASuspended(ctx, final.OwnerID); err != nil {
				return err
			}
			suspended = final
		}
		return nil
	})
	if err != nil {
		return err
	}
	if suspended != nil {
		uid := suspended.OwnerID
		s.audit(ctx, &uid, "wa.tenant_suspended", "user", uid.String(), map[string]any{
			"blast_id": blastID.String(), "failed": suspended.FailedCount, "sent": suspended.SentCount,
		})
	}
	return nil
}

// meetsSuspendThreshold memeriksa ambang suspensi otomatis dari blast final.
func (s *Service) meetsSuspendThreshold(final *sqlc.WaBlast) bool {
	if final.FailedCount < SuspendMinFailed {
		return false
	}
	total := final.SentCount + final.FailedCount
	return total > 0 && float64(final.FailedCount) > SuspendFailRate*float64(total)
}

// ---------- Baca (owner) ----------

// GetBlast mengambil blast + recipient-nya (owner saja).
func (s *Service) GetBlast(ctx context.Context, userID, invitationID, blastID uuid.UUID) (*BlastDetail, error) {
	var out *BlastDetail
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		b, err := q.GetBlast(ctx, blastID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("blast tidak ditemukan")
			}
			return err
		}
		if b.InvitationID != invitationID || b.OwnerID != userID {
			return fmt.Errorf("blast tidak ditemukan")
		}
		rows, err := q.ListBlastRecipients(ctx, sqlc.ListBlastRecipientsParams{
			BlastID: blastID, Limit: 500, Offset: 0,
		})
		if err != nil {
			return err
		}
		if rows == nil {
			rows = []sqlc.WaBlastRecipient{}
		}
		out = &BlastDetail{Blast: b, Recipients: rows}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListBlasts mengambil daftar blast satu undangan (terbaru dulu) beserta
// total keseluruhan blast undangan itu (QA-BLAST-01: total harus jumlah
// semua blast, bukan ukuran halaman, agar paginasi dashboard benar).
func (s *Service) ListBlasts(ctx context.Context, userID, invitationID uuid.UUID, limit, offset int) ([]sqlc.WaBlast, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var rows []sqlc.WaBlast
	var total int64
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		inv, err := q.GetInvitationByID(ctx, invitationID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("undangan tidak ditemukan")
			}
			return err
		}
		if inv.OwnerID != userID {
			return fmt.Errorf("undangan tidak ditemukan")
		}
		n, err := q.CountBlastsByInvitation(ctx, invitationID)
		if err != nil {
			return err
		}
		total = n
		r, err := q.ListBlastsByInvitation(ctx, sqlc.ListBlastsByInvitationParams{
			InvitationID: invitationID, Limit: int32(limit), Offset: int32(offset),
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
		rows = []sqlc.WaBlast{}
	}
	return rows, total, nil
}

// ---------- Opt-out (STOP) ----------

// OptOut mencatat nomor sebagai opt-out (STOP). Idempoten — nomor yang
// sudah opt-out tetap opt-out. Dipakai endpoint owner/support dan (nanti)
// webhook inbound provider BSP.
func (s *Service) OptOut(ctx context.Context, phone, reason string) error {
	phone = strings.TrimSpace(phone)
	if !phoneRe.MatchString(phone) {
		return fmt.Errorf("nomor telepon harus format E.164 (+62...)")
	}
	if reason == "" {
		reason = "stop"
	}
	q := sqlc.New(s.Pool)
	if _, err := q.InsertOptOut(ctx, sqlc.InsertOptOutParams{PhoneE164: phone, Reason: reason}); err != nil {
		return err
	}
	s.audit(ctx, nil, "wa.opted_out", "wa_opt_out", maskPhone(phone), map[string]any{"reason": reason})
	return nil
}

// maskPhone menyamarkan nomor untuk log/audit (+62812***7890).
func maskPhone(phone string) string {
	if len(phone) <= 6 {
		return "***"
	}
	return phone[:5] + "***" + phone[len(phone)-2:]
}

// ---------- Pengiriman (worker River) ----------

// SendMessage mengirim satu pesan blast (dipanggil worker River dengan
// recipient ID saja — payload job tidak memuat data pribadi, Lampiran A).
// Idempoten: recipient yang sudah bukan 'queued' dilewati. Gagal sementara
// provider dikembalikan sebagai error agar River me-retry (maksimal
// MaxSendAttempts); setelah itu recipient dinyatakan gagal final.
func (s *Service) SendMessage(ctx context.Context, recipientID uuid.UUID) error {
	if s.SystemPool == nil {
		return fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	if s.Provider == nil {
		return fmt.Errorf("provider WA tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	rec, err := q.GetBlastRecipient(ctx, recipientID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil // recipient terhapus bersama blast — tidak ada yang dikirim
		}
		return err
	}
	if rec.Status != "queued" {
		return nil // sudah diproses (retry River / duplikat job) — idempoten
	}
	blast, err := q.GetBlast(ctx, rec.BlastID)
	if err != nil {
		return err
	}

	// Serialisasi pengiriman per owner (advisory lock sesi): cek circuit
	// breaker di bawah adalah check-then-send — tanpa lock, dua worker
	// paralel sama-sama membaca sentToday di bawah cap lalu sama-sama
	// mengirim, cap harian tenant terlampaui (race ini tertangkap saat
	// suite flow test pertama kali dijalankan satu DB di CI: blast
	// breaker selesai 'done', bukan 'partially_failed'). Lock per owner
	// membuat hitung -> kirim -> tandai atomik terhadap pengiriman owner
	// yang sama; tenant berbeda tetap paralel. Harga: kirim satu tenant
	// serial mengikuti latensi provider — dapat diterima (provider WA
	// sendiri ber-rate-limit; cap adalah gerbang biaya, bukan target
	// throughput). Cap GLOBAL masih bisa terlampaui sebatas jumlah
	// tenant yang mengirim bersamaan persis di batas — backstop biaya
	// kasar, bukan kuota ketat. Antrean "wa" hanya 2 worker (jobs.go)
	// dan pool default >= 4 koneksi, jadi penunggu lock tidak bisa
	// menghabiskan pool dan mengunci pemegang lock.
	lockConn, err := s.SystemPool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lockConn.Release()
	if _, err := lockConn.Exec(ctx,
		"SELECT pg_advisory_lock(hashtextextended($1, 7919))", blast.OwnerID.String()); err != nil {
		return err
	}
	defer func() {
		// Unlock wajib jalan walau ctx job sudah batal.
		_, _ = lockConn.Exec(context.Background(),
			"SELECT pg_advisory_unlock(hashtextextended($1, 7919))", blast.OwnerID.String())
	}()
	// Status recipient dicek ulang di dalam lock: job duplikat/retry yang
	// menunggu lock tidak boleh mengirim ulang recipient yang baru saja
	// ditandai terminal oleh pemegang lock sebelumnya.
	rec, err = q.GetBlastRecipient(ctx, recipientID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	if rec.Status != "queued" {
		return nil
	}
	if blast.Status == "suspended" {
		return s.failRecipient(ctx, rec, blast, "blast ditangguhkan")
	}
	// Tandai blast sedang mengirim (best-effort).
	_, _ = q.SetBlastStatus(ctx, sqlc.SetBlastStatusParams{ID: blast.ID, Status: "sending"})

	// STOP dihormati ulang saat kirim (opt-out bisa masuk setelah blast dibuat).
	optedOut, err := q.IsOptedOut(ctx, rec.PhoneE164)
	if err != nil {
		return err
	}
	if optedOut {
		if _, err := q.MarkRecipientOptedOut(ctx, sqlc.MarkRecipientOptedOutParams{
			ID: rec.ID, Error: strPtr("nomor opt-out (STOP)"),
		}); err != nil {
			return err
		}
		return s.finalizeIfDoneSystem(ctx, blast.ID)
	}

	// Circuit breaker harian — dicek ulang per pesan agar blast panjang
	// berhenti di tengah bila batas tercapai di tengah jalan.
	tenantCap := s.DailyTenantCapOverride
	if tenantCap <= 0 {
		tenantCap, err = q.SumQuotasByOwner(ctx, blast.OwnerID)
		if err != nil {
			return err
		}
	}
	sentToday, err := q.CountSentTodayByOwner(ctx, blast.OwnerID)
	if err != nil {
		return err
	}
	if sentToday >= tenantCap {
		return s.failRecipient(ctx, rec, blast, "circuit breaker: batas harian WA tercapai")
	}
	sentGlobal, err := q.CountSentTodayGlobal(ctx)
	if err != nil {
		return err
	}
	if sentGlobal >= s.globalCap() {
		return s.failRecipient(ctx, rec, blast, "circuit breaker: batas harian WA global tercapai")
	}

	// Susun pesan dari data undangan + tamu (baca saat eksekusi — payload
	// job hanya ID, data pribadi tidak pernah masuk antrean).
	msg, err := s.buildTemplateMessage(ctx, q, blast, rec)
	if err != nil {
		return err
	}
	providerMsgID, err := s.Provider.SendTemplate(ctx, msg)
	if err != nil {
		// Gagal sementara: naikkan attempts; River me-retry sampai batas.
		if _, aerr := q.IncrementRecipientAttempts(ctx, rec.ID); aerr != nil {
			return aerr
		}
		if rec.Attempts+1 >= MaxSendAttempts {
			return s.failRecipient(ctx, rec, blast, truncateErr(err))
		}
		return err // River retry dengan backoff
	}
	if _, err := q.MarkRecipientSent(ctx, sqlc.MarkRecipientSentParams{
		ID: rec.ID, ProviderMsgID: &providerMsgID,
	}); err != nil {
		return err
	}
	if _, err := q.UpdateBlastCounts(ctx, sqlc.UpdateBlastCountsParams{
		ID: blast.ID, SentCount: 1, FailedCount: 0,
	}); err != nil {
		return err
	}
	return s.finalizeIfDoneSystem(ctx, blast.ID)
}

// failRecipient menandai recipient gagal final + menaikkan failed_count +
// finalisasi bila sudah tidak ada yang queued.
func (s *Service) failRecipient(ctx context.Context, rec sqlc.WaBlastRecipient, blast sqlc.WaBlast, reason string) error {
	q := sqlc.New(s.SystemPool)
	if _, err := q.MarkRecipientFailed(ctx, sqlc.MarkRecipientFailedParams{ID: rec.ID, Error: &reason}); err != nil {
		return err
	}
	if _, err := q.UpdateBlastCounts(ctx, sqlc.UpdateBlastCountsParams{ID: blast.ID, SentCount: 0, FailedCount: 1}); err != nil {
		return err
	}
	return s.finalizeIfDoneSystem(ctx, blast.ID)
}

// buildTemplateMessage menyusun pesan template untuk satu recipient dari
// data undangan saat ini (nama mempelai + tanggal acara pertama) dan nama
// tamu. Tautan = tautan personal tamu bila token tautannya tersedia
// (recipientLink), selain itu URL publik undangan.
func (s *Service) buildTemplateMessage(ctx context.Context, q *sqlc.Queries, blast sqlc.WaBlast, rec sqlc.WaBlastRecipient) (wa.TemplateMessage, error) {
	inv, err := q.GetInvitationByID(ctx, blast.InvitationID)
	if err != nil {
		return wa.TemplateMessage{}, err
	}
	guestName := "Tamu"
	if rec.GuestID.Valid {
		if g, err := q.GetGuestByID(ctx, rec.GuestID.Bytes); err == nil {
			guestName = g.Name
		}
	}
	couple, eventDate := invitationTitle(inv, q, blast.InvitationID, ctx)
	link := s.recipientLink(ctx, inv.Slug, rec)
	tpl, params, _, err := wa.Render(wa.Category(blast.Category), blast.Language, wa.Vars{
		GuestName: guestName, CoupleName: couple, EventDate: eventDate, InviteLink: link,
	})
	if err != nil {
		return wa.TemplateMessage{}, err
	}
	return wa.TemplateMessage{
		To: rec.PhoneE164, TemplateName: tpl.Name, Language: tpl.Language, Params: params,
	}, nil
}

// invitationTitle mengambil nama mempelai + tanggal acara pertama dari data
// undangan (bila data belum diisi, pakai judul undangan dan tanggal kosong).
func invitationTitle(inv sqlc.Invitation, q *sqlc.Queries, invitationID uuid.UUID, ctx context.Context) (string, string) {
	couple := inv.Title
	eventDate := ""
	row, err := q.GetInvitationData(ctx, invitationID)
	if err == nil {
		var data render.InvitationData
		if json.Unmarshal(row.Data, &data) == nil {
			names := strings.TrimSpace(data.GroomName)
			if data.BrideName != "" {
				if names != "" {
					names += " & "
				}
				names += strings.TrimSpace(data.BrideName)
			}
			if names != "" {
				couple = names
			}
			if len(data.Events) > 0 {
				eventDate = strings.TrimSpace(data.Events[0].Date)
				if data.Events[0].Time != "" {
					eventDate += " " + strings.TrimSpace(data.Events[0].Time)
				}
			}
		}
	}
	return couple, eventDate
}

// inviteLink adalah URL publik undangan (tanpa token).
func (s *Service) inviteLink(slug string) string {
	if s.BaseURL != "" {
		return s.BaseURL + "/i/" + slug
	}
	return "/i/" + slug
}

// recipientLink menyusun tautan untuk satu recipient: tautan PERSONAL
// tamu (/i/<slug>?t=<token tautan>) bila recipient punya token tautan
// terenkripsi yang bisa dibuka; selain itu URL publik. Kegagalan dekripsi
// (kunci berganti, data rusak, recipient lama sebelum migrasi 00016)
// TIDAK menggagalkan pengiriman — cukup dicatat, tautan publik dipakai.
func (s *Service) recipientLink(ctx context.Context, slug string, rec sqlc.WaBlastRecipient) string {
	if s.LinkKey == nil || rec.LinkTokenEnc == nil || *rec.LinkTokenEnc == "" {
		return s.inviteLink(slug)
	}
	raw, err := openLinkToken(s.LinkKey, *rec.LinkTokenEnc)
	if err != nil {
		s.log().WarnContext(ctx, "blast: token tautan tidak bisa didekripsi, pakai tautan publik",
			slog.String("recipient_id", rec.ID.String()), slog.Any("error", err))
		return s.inviteLink(slug)
	}
	return s.inviteLink(slug) + "?t=" + raw
}

// finalizeTx menyelesaikan blast di dalam transaksi pemanggil bila sudah
// tidak ada lagi recipient 'queued'. Kunci baris blast agar dua worker
// tidak finalisasi bersamaan. Mengembalikan blast final (nil bila belum
// waktunya finalisasi / sudah terminal sebelumnya).
func (s *Service) finalizeTx(ctx context.Context, q *sqlc.Queries, blastID uuid.UUID) (*sqlc.WaBlast, error) {
	blast, err := q.LockBlastForUpdate(ctx, blastID)
	if err != nil {
		return nil, err
	}
	if blast.Status == "done" || blast.Status == "failed" || blast.Status == "partially_failed" {
		return nil, nil
	}
	queued, err := q.CountRecipientsByStatus(ctx, sqlc.CountRecipientsByStatusParams{BlastID: blastID, Status: "queued"})
	if err != nil {
		return nil, err
	}
	if queued > 0 {
		return nil, nil
	}
	status := "done"
	switch {
	case blast.FailedCount == 0:
		status = "done"
	case blast.SentCount == 0:
		status = "failed"
	default:
		status = "partially_failed"
	}
	final, err := q.FinalizeBlast(ctx, sqlc.FinalizeBlastParams{ID: blastID, Status: status})
	if err != nil {
		return nil, err
	}
	return &final, nil
}

// finalizeIfDoneSystem menyelesaikan blast bila sudah waktunya (jalur
// worker, pool sistem). Dipanggil setelah setiap pesan terminal.
// Finalisasi + suspensi otomatis berjalan dalam SATU transaksi agar tidak
// ada jendela di mana blast sudah 'failed' tetapi tenant belum
// ditangguhkan (dan masih bisa membuat blast baru). Kegagalan suspensi
// tidak menggagalkan finalisasi — hanya di-log keras (grant diuji).
func (s *Service) finalizeIfDoneSystem(ctx context.Context, blastID uuid.UUID) error {
	tx, err := s.SystemPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)
	final, err := s.finalizeTx(ctx, q, blastID)
	if err != nil {
		return err
	}
	var suspended *sqlc.WaBlast
	var suspendErr error
	if final != nil && s.meetsSuspendThreshold(final) {
		if _, err := q.SetUserWASuspended(ctx, final.OwnerID); err != nil {
			suspendErr = err
		} else {
			suspended = final
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if suspendErr != nil {
		s.log().ErrorContext(ctx, "blast: gagal mencatat suspensi tenant (blast tetap selesai)",
			slog.Any("error", suspendErr), slog.String("blast_id", blastID.String()))
	}
	if suspended != nil {
		uid := suspended.OwnerID
		s.audit(ctx, &uid, "wa.tenant_suspended", "user", uid.String(), map[string]any{
			"blast_id": blastID.String(), "failed": suspended.FailedCount, "sent": suspended.SentCount,
		})
		s.log().WarnContext(ctx, "blast: tenant ditangguhkan otomatis (tingkat gagal WA tinggi)",
			slog.String("owner_id", uid.String()), slog.String("blast_id", blastID.String()))
	}
	return nil
}

func strPtr(s string) *string { return &s }

func truncateErr(err error) string {
	msg := err.Error()
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}

func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
