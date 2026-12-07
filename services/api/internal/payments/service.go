// Package payments mengimplementasikan Order & Pembayaran Duitku (PRD-v2 §5.3).
//
// Prinsip keamanan yang ditegakkan di sini (arsitektur v2 §5.3-5.4,
// security-review-v2 §3):
//   - Harga selalu dihitung ulang server dari packages; nominal/kuota dari
//     client tidak pernah dipercaya. Snapshot paket dibekukan di order.
//   - Callback Duitku adalah PEMICU, bukan bukti bayar. Status akhir hanya
//     diputuskan dari re-query transactionStatus (GetTransactionStatus).
//     Bila re-query gagal/timeout, order tetap pending_payment — rekonsiliasi
//     River yang menyelesaikan, bukan callback mentah.
//   - Balasan SUCCESS hanya setelah transaksi DB (ledger + transisi status +
//     fulfillment) ter-commit.
//   - Idempotensi: ledger webhook_events (kunci unik) + kunci baris order
//     (SELECT ... FOR UPDATE) + index unik parsial satu pembayaran sukses
//     per order + guard status di WHERE. Callback duplikat / berlomba
//     menghasilkan tepat satu fulfillment.
//   - Signature callback diverifikasi konstan-waktu; merchantCode dicocokkan;
//     nominal di-parse ketat (digit murni) dan dicocokkan ke order.
//   - Callback berjalan pada pool peran saas_worker (sistem), BUKAN pool api:
//     proses callback lintas tenant tanpa sesi user — policy RLS
//     orders_system_worker (migrasi 00005). Pool api tidak pernah bisa
//     menulis order tanpa konteks tenant.
//   - merchantKey / signature TIDAK PERNAH dicatat ke log, audit, atau
//     payload ledger (payload ledger menyimpan form callback TANPA signature).
package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/invitations"
)

// ErrNotConfigured: Duitku / pool sistem belum dikonfigurasi.
var ErrNotConfigured = errors.New("pembayaran belum dikonfigurasi")

// ErrOrderNotFound dipakai agar pemanggil tidak membedakan "tidak ada" vs
// "bukan milik user" (anti-oracle status order, Rizky v2 §3.2).
var ErrOrderNotFound = errors.New("order tidak ditemukan")

// ErrPackageNotFound: kode paket tidak ada / tidak aktif.
var ErrPackageNotFound = errors.New("paket tidak ditemukan")

// ErrReceiptEmail: email struk tidak ada / tidak valid.
var ErrReceiptEmail = errors.New("email struk wajib diisi dan valid")

// Service adalah layanan order & pembayaran.
type Service struct {
	API      *pgxpool.Pool // peran saas_api — operasi tenant (butuh app.user_id)
	System   *pgxpool.Pool // peran saas_worker — callback sinkron + rekonsiliasi; nil = callback nonaktif
	Duitku   *duitku.Client
	Audit    *audit.Writer // penulis audit jalur api (pool API)
	SysAudit *audit.Writer // penulis audit jalur sistem (pool worker); boleh nil
	Logger   *slog.Logger

	CallbackURL string // URL publik callback (didaftarkan ke Duitku)
	ReturnURL   string // URL kembali ke dashboard setelah bayar (UX saja)

	OrderTTL        time.Duration // default 24 jam
	ReconcileMinAge time.Duration // default 10 menit
	ReconcileBatch  int           // default 100 order per jalan
}

// NewService merakit Service. system boleh nil (callback sinkron nonaktif —
// fail-closed 503); sysAudit boleh nil (audit sistem dilewati bila tidak ada
// pool worker, mis. test tanpa DSN worker).
func NewService(api, system *pgxpool.Pool, dc *duitku.Client, auditW, sysAuditW *audit.Writer, logger *slog.Logger, callbackURL, returnURL string) *Service {
	return &Service{
		API: api, System: system, Duitku: dc,
		Audit: auditW, SysAudit: sysAuditW, Logger: logger,
		CallbackURL: callbackURL, ReturnURL: returnURL,
	}
}

// CustomerInfo adalah data pembeli untuk pembuatan transaksi POP.
type CustomerInfo struct {
	DisplayName  string
	Email        string // boleh kosong bila akun OTP-only (dipakai receipt_email bila ada)
	Phone        string
	ReceiptEmail string // opsional: email struk bila berbeda dari email akun
}

// CreateOrderResult adalah hasil pembuatan order + transaksi POP.
type CreateOrderResult struct {
	Order      sqlc.Order
	PaymentURL string
	ExpiresAt  time.Time
}

func (s *Service) orderTTL() time.Duration {
	if s.OrderTTL > 0 {
		return s.OrderTTL
	}
	return 24 * time.Hour
}

func (s *Service) reconcileMinAge() time.Duration {
	if s.ReconcileMinAge > 0 {
		return s.ReconcileMinAge
	}
	return 10 * time.Minute
}

func (s *Service) reconcileBatch() int {
	if s.ReconcileBatch > 0 {
		return s.ReconcileBatch
	}
	return 100
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// newPublicCode membuat merchantOrderId: "SU-YYYYMMDD-" + 12 hex acak.
// Panjang total 24 karakter (batas Duitku 50). Unik ditegakkan constraint DB;
// pemanggil mengulang bila bentrok.
func newPublicCode(now time.Time) (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("SU-%s-%s", now.Format("20060102"), hex.EncodeToString(b)), nil
}

func packageSnapshot(p sqlc.Package) ([]byte, error) {
	snap := map[string]any{
		"code":                    p.Code,
		"name":                    p.Name,
		"price_idr":               p.PriceIdr,
		"strikethrough_price_idr": p.StrikethroughPriceIdr,
		"limits":                  json.RawMessage(p.Limits),
	}
	return json.Marshal(snap)
}

// ListPackages mengembalikan paket aktif (katalog publik, tanpa auth).
func (s *Service) ListPackages(ctx context.Context) ([]sqlc.Package, error) {
	return sqlc.New(s.API).ListActivePackages(ctx)
}

// userProfile memuat profil user untuk data pembeli POP (nama/email/telepon).
func (s *Service) userProfile(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	return sqlc.New(s.API).GetUserByID(ctx, userID)
}

// CreateOrder membuat order + transaksi POP Duitku.
// Urutan: (1) tx tenant: order draft + payment initiated; (2) panggil Duitku
// DI LUAR transaksi (jangan menahan tx saat network call); (3) tx tenant:
// draft -> pending_payment + simpan reference. Bila (2) atau (3) gagal,
// draft dibatalkan sebagai kompensasi (QA-PAY-04) — user tidak lagi melihat
// order draft menggantung; job kedaluwarsa 24 jam tetap menjadi backstop
// bila kompensasi ini sendiri gagal.
func (s *Service) CreateOrder(ctx context.Context, userID uuid.UUID, packageCode string, cust CustomerInfo) (*CreateOrderResult, error) {
	if s.Duitku == nil || !s.Duitku.Configured() {
		return nil, ErrNotConfigured
	}
	q := sqlc.New(s.API)
	pkg, err := q.GetPackageByCode(ctx, packageCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", ErrPackageNotFound, packageCode)
		}
		return nil, err
	}
	// Email struk: dari body, bila kosong dari akun; bila akun pun tidak
	// punya email (OTP-only), checkout ditolak tegas — Duitku memakai email
	// untuk struk & pemulihan transaksi.
	receiptEmail := strings.TrimSpace(cust.ReceiptEmail)
	if receiptEmail == "" {
		receiptEmail = strings.TrimSpace(cust.Email)
	}
	if receiptEmail == "" {
		return nil, ErrReceiptEmail
	}
	if !strings.Contains(receiptEmail, "@") {
		return nil, ErrReceiptEmail
	}

	now := time.Now()
	expiresAt := now.Add(s.orderTTL())
	snap, err := packageSnapshot(pkg)
	if err != nil {
		return nil, err
	}

	var order sqlc.Order
	var payment sqlc.Payment
	// Percobaan bentrok public_code (unik) diulang maks 3x dengan kode baru.
	for attempt := 0; attempt < 3; attempt++ {
		code, err := newPublicCode(now)
		if err != nil {
			return nil, err
		}
		err = db.WithTenantTx(ctx, s.API, userID, func(tq *sqlc.Queries) error {
			o, err := tq.CreateOrder(ctx, sqlc.CreateOrderParams{
				PublicCode:      code,
				UserID:          userID,
				PackageID:       pkg.ID,
				PackageSnapshot: snap,
				AmountIdr:       pkg.PriceIdr,
				ExpiresAt:       &expiresAt,
			})
			if err != nil {
				return err
			}
			p, err := tq.CreatePayment(ctx, sqlc.CreatePaymentParams{
				OrderID:   o.ID,
				AmountIdr: pkg.PriceIdr,
			})
			if err != nil {
				return err
			}
			order, payment = o, p
			return nil
		})
		if err == nil {
			break
		}
		if isUniqueViolation(err) && attempt < 2 {
			continue
		}
		return nil, fmt.Errorf("buat order: %w", err)
	}
	s.auditAPI(ctx, &userID, "order.created", "order", order.PublicCode, map[string]any{
		"package_code": pkg.Code, "amount_idr": pkg.PriceIdr,
	})

	// (2) Transaksi POP — di luar transaksi DB.
	inv, err := s.Duitku.CreateInvoice(ctx, duitku.CreateInvoiceRequest{
		PaymentAmount:   pkg.PriceIdr,
		MerchantOrderID: order.PublicCode,
		ProductDetails:  "Paket " + pkg.Name + " — Undangan Digital",
		CustomerVaName:  cust.DisplayName,
		Email:           receiptEmail,
		PhoneNumber:     cust.Phone,
		CallbackURL:     s.CallbackURL,
		ReturnURL:       s.ReturnURL,
		ExpiryMinutes:   int(s.orderTTL().Minutes()),
	})
	if err != nil {
		s.log().ErrorContext(ctx, "duitku createInvoice gagal",
			slog.String("order", order.PublicCode), slog.Any("error", err))
		s.auditAPI(ctx, &userID, "order.payment_initiated_failed", "order", order.PublicCode, map[string]any{
			"package_code": pkg.Code, "reason": "duitku_create_invoice_failed",
		})
		// Kompensasi (QA-PAY-04): draft + payment initiated tidak boleh
		// menggantung. Rollback transaksional langkah (1) tidak mungkin
		// karena panggilan network Duitku sengaja di luar transaksi DB.
		s.cancelDraftOrder(ctx, userID, order, payment, "duitku_create_invoice_failed")
		return nil, fmt.Errorf("gagal membuat transaksi pembayaran: %w", err)
	}

	// (3) draft -> pending_payment + simpan reference.
	err = db.WithTenantTx(ctx, s.API, userID, func(tq *sqlc.Queries) error {
		locked, err := tq.LockOrderByID(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked.Status != "draft" {
			return fmt.Errorf("order %s berstatus %s, harap draft", order.PublicCode, locked.Status)
		}
		n, err := tq.MarkOrderPending(ctx, sqlc.MarkOrderPendingParams{ID: order.ID, ExpiresAt: &expiresAt})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("order %s gagal beralih ke pending_payment", order.PublicCode)
		}
		n, err = tq.SetPaymentPending(ctx, sqlc.SetPaymentPendingParams{ID: payment.ID, GatewayTxID: &inv.Reference})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("payment order %s gagal beralih ke pending", order.PublicCode)
		}
		return nil
	})
	if err != nil {
		s.log().ErrorContext(ctx, "order gagal beralih ke pending_payment setelah POP dibuat",
			slog.String("order", order.PublicCode), slog.String("reference", inv.Reference), slog.Any("error", err))
		// Kompensasi yang sama (QA-PAY-04): transaksi POP sudah dibuat di
		// Duitku, tetapi user tidak pernah menerima payment URL (CreateOrder
		// gagal) sehingga invoice itu tidak dapat dibayar lewat alur normal;
		// bila uang tetap masuk belakangan, callback menemui order
		// cancelled dan masuk jalur late_success (penanganan manual),
		// sama seperti order expired.
		s.cancelDraftOrder(ctx, userID, order, payment, "order_activation_failed")
		return nil, fmt.Errorf("gagal mengaktifkan order: %w", err)
	}
	s.auditAPI(ctx, &userID, "order.payment_initiated", "order", order.PublicCode, map[string]any{
		"package_code": pkg.Code, "reference": inv.Reference,
	})
	order.Status = "pending_payment"
	return &CreateOrderResult{Order: order, PaymentURL: inv.PaymentURL, ExpiresAt: expiresAt}, nil
}

// cancelDraftOrder membatalkan order draft + menandai payment-nya gagal
// dalam satu transaksi tenant (QA-PAY-04). Dipakai sebagai kompensasi saat
// checkout tidak dapat dilanjutkan (CreateInvoice gagal / aktivasi pending
// gagal). Bila kompensasi ini sendiri gagal (mis. DB mati sesaat), error
// dicatat dan TIDAK menutupi error asli pemanggil — job kedaluwarsa 24 jam
// (CancelStaleDrafts) tetap menjadi backstop.
func (s *Service) cancelDraftOrder(ctx context.Context, userID uuid.UUID, order sqlc.Order, payment sqlc.Payment, reason string) {
	err := db.WithTenantTx(ctx, s.API, userID, func(tq *sqlc.Queries) error {
		locked, err := tq.LockOrderByID(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked.Status != "draft" {
			return nil // sudah maju / dibatalkan jalur lain — bukan error
		}
		if _, err := tq.CancelOrder(ctx, order.ID); err != nil {
			return err
		}
		if _, err := tq.SetPaymentFailed(ctx, payment.ID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		s.log().ErrorContext(ctx, "kompensasi batalkan draft gagal",
			slog.String("order", order.PublicCode), slog.String("reason", reason), slog.Any("error", err))
		return
	}
	s.auditAPI(ctx, &userID, "order.cancelled", "order", order.PublicCode, map[string]any{
		"reason": reason,
	})
}

// GetOrder mengembalikan order milik user (404 seragam untuk tidak ada /
// bukan milik — anti-oracle status order).
func (s *Service) GetOrder(ctx context.Context, userID, orderID uuid.UUID) (sqlc.Order, error) {
	var order sqlc.Order
	err := db.WithTenantRead(ctx, s.API, userID, func(q *sqlc.Queries) error {
		o, err := q.GetOrderByID(ctx, orderID)
		if err != nil {
			return err
		}
		if o.UserID != userID {
			return pgx.ErrNoRows
		}
		order = o
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return order, ErrOrderNotFound
		}
		return order, err
	}
	return order, nil
}

// ListOrders mengembalikan riwayat order user (limit dijepit 1..100).
func (s *Service) ListOrders(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]sqlc.Order, int64, error) {
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	var orders []sqlc.Order
	var total int64
	err := db.WithTenantRead(ctx, s.API, userID, func(q *sqlc.Queries) error {
		n, err := q.CountOrdersByUser(ctx, userID)
		if err != nil {
			return err
		}
		total = n
		os, err := q.ListOrdersByUser(ctx, sqlc.ListOrdersByUserParams{
			UserID: userID, Limit: limit, Offset: offset,
		})
		if err != nil {
			return err
		}
		orders = os
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if orders == nil {
		orders = []sqlc.Order{}
	}
	return orders, total, nil
}

// ---------- Callback Duitku ----------

// CallbackOutcome adalah hasil pemrosesan satu callback.
type CallbackOutcome string

const (
	// OutcomeProcessed: callback diproses, status order berubah / ditegaskan.
	OutcomeProcessed CallbackOutcome = "processed"
	// OutcomeDuplicate: event sudah pernah diproses (atau order sudah final).
	OutcomeDuplicate CallbackOutcome = "duplicate"
	// OutcomePending: gateway menyatakan transaksi masih pending.
	OutcomePending CallbackOutcome = "pending"
	// OutcomeFailed: gateway menyatakan transaksi gagal — payment ditandai gagal.
	OutcomeFailed CallbackOutcome = "failed"
	// OutcomeLateSuccess: gateway menyatakan lunas TAPI order sudah kedaluwarsa/
	// dibatalkan — TIDAK diaktivasi senyap; butuh refund / aktivasi manual ter-audit.
	OutcomeLateSuccess CallbackOutcome = "late_success"
)

// ErrCallbackTransient: kegagalan sementara (re-query gagal / DB error) —
// pemanggil harus membalas non-200 agar Duitku mengulang.
var ErrCallbackTransient = errors.New("callback gagal sementara, coba lagi")

// ProcessCallback memproses satu callback Duitku secara sinkron.
// Form yang diterima HARUS sudah di-parse pemanggil (r.ParseForm).
// Aturan: verifikasi signature -> cocokkan merchantCode & nominal -> re-query
// status (satu-satunya penentu akhir) -> SATU transaksi DB (ledger +
// transisi + fulfillment) -> commit -> baru SUCCESS.
func (s *Service) ProcessCallback(ctx context.Context, form url.Values) (CallbackOutcome, error) {
	if s.System == nil || s.Duitku == nil || !s.Duitku.Configured() {
		return "", ErrNotConfigured
	}
	merchantCode := form.Get("merchantCode")
	amountStr := form.Get("amount")
	merchantOrderID := form.Get("merchantOrderId")
	resultCode := form.Get("resultCode")
	reference := form.Get("reference")
	paymentCode := form.Get("paymentCode")
	signature := form.Get("signature")

	if merchantCode == "" || amountStr == "" || merchantOrderID == "" || resultCode == "" || reference == "" || signature == "" {
		s.log().WarnContext(ctx, "callback duitku: field wajib hilang",
			slog.String("merchantOrderId", merchantOrderID))
		return "", fmt.Errorf("callback: field wajib hilang")
	}
	if merchantCode != s.Duitku.MerchantCode {
		s.sysAudit(ctx, nil, "payment.callback.signature_failed", "order", merchantOrderID,
			map[string]any{"reason": "merchant_code_mismatch"})
		s.log().WarnContext(ctx, "callback duitku: merchantCode bukan milik kita",
			slog.String("merchantOrderId", merchantOrderID))
		return "", fmt.Errorf("callback: merchantCode tidak cocok")
	}
	if !duitku.VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, s.Duitku.APIKey, signature) {
		s.sysAudit(ctx, nil, "payment.callback.signature_failed", "order", merchantOrderID,
			map[string]any{"reason": "signature_mismatch"})
		s.log().WarnContext(ctx, "callback duitku: signature tidak cocok",
			slog.String("merchantOrderId", merchantOrderID))
		return "", fmt.Errorf("callback: signature tidak cocok")
	}
	amount, err := duitku.ParseStrictAmount(amountStr)
	if err != nil {
		s.sysAudit(ctx, nil, "payment.callback.signature_failed", "order", merchantOrderID,
			map[string]any{"reason": "amount_format"})
		return "", fmt.Errorf("callback: %w", err)
	}

	sysQ := sqlc.New(s.System)
	order, err := sysQ.GetOrderByPublicCode(ctx, merchantOrderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.sysAudit(ctx, nil, "payment.callback.unknown_order", "order", merchantOrderID, nil)
			s.log().WarnContext(ctx, "callback duitku: order tidak dikenal",
				slog.String("merchantOrderId", merchantOrderID))
			return "", fmt.Errorf("callback: order tidak dikenal")
		}
		return "", fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}
	if amount != order.AmountIdr {
		s.sysAudit(ctx, nil, "payment.callback.amount_mismatch", "order", merchantOrderID,
			map[string]any{"expected_idr": order.AmountIdr, "got_idr": amount})
		s.log().WarnContext(ctx, "callback duitku: nominal tidak cocok",
			slog.String("merchantOrderId", merchantOrderID))
		return "", fmt.Errorf("callback: nominal tidak cocok dengan order")
	}

	// Re-query adalah penentu akhir — di luar transaksi DB.
	st, err := s.Duitku.GetTransactionStatus(ctx, merchantOrderID)
	if err != nil {
		s.log().WarnContext(ctx, "callback duitku: re-query status gagal",
			slog.String("merchantOrderId", merchantOrderID), slog.Any("error", err))
		return "", fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}
	if st.Amount != order.AmountIdr {
		s.sysAudit(ctx, nil, "payment.callback.amount_mismatch", "order", merchantOrderID,
			map[string]any{"expected_idr": order.AmountIdr, "got_idr": st.Amount, "source": "requery"})
		return "", fmt.Errorf("callback: nominal re-query tidak cocok dengan order")
	}

	// Satu transaksi: ledger + kunci baris + transisi + fulfillment.
	// Kunci ledger = reference + resultCode + HASIL RE-QUERY (statusCode).
	// Alasan (perbaikan QA-PAY-01): "processed" di ledger berarti kombinasi
	// (reference, resultCode, hasil re-query) itu sudah diputuskan sampai
	// terminal UNTUK HASIL TERSEBUT. Callback sukses yang re-query-nya masih
	// pending (01) tercatat sebagai REF:00:01; callback identik berikutnya
	// yang re-query-nya sudah 00 adalah event BERBEDA (REF:00:00) dan
	// diproses normal — tidak lagi ditelan sebagai duplikat. Opsi lain yang
	// ditolak: (b) tidak menandai outcome pending sebagai terminal — butuh
	// pengerjaan ulang deteksi duplikat (baca event lama, periksa flag
	// processed/outcome, tangani lomba antar-callback) dan mengubah makna
	// processed_at; (c) re-query ulang pada OutcomeDuplicate — membuat
	// setiap callback duplikat menghantam API Duitku (latensi + rate-limit)
	// dan mencampur dedup dengan pemrosesan ulang. Invarian satu-fulfillment
	// TIDAK dibawa kunci ledger — ia ditegakkan guard status FulfillOrder +
	// kunci baris + index unik parsial payment sukses — sehingga kunci yang
	// berbeda tidak pernah bisa mengaktivasi ganda.
	eventKey := reference + ":" + resultCode + ":" + st.StatusCode
	payload, _ := json.Marshal(redactedCallbackPayload(form))
	outcome, fulfill, late, err := s.processCallbackTx(ctx, order, eventKey, payload, st, reference, paymentCode)
	if err != nil {
		return "", err
	}
	// Audit SETELAH commit (bila transaksi batal, tidak ada jejak palsu).
	owner := order.UserID
	switch {
	case fulfill:
		s.sysAudit(ctx, &owner, "order.fulfilled", "order", order.PublicCode,
			map[string]any{"reference": reference, "amount_idr": order.AmountIdr})
	case late:
		s.sysAudit(ctx, &owner, "payment.late_success", "order", order.PublicCode,
			map[string]any{"reference": reference, "amount_idr": order.AmountIdr, "order_status": order.Status})
		s.log().ErrorContext(ctx, "callback duitku: pembayaran lunas untuk order yang sudah final",
			slog.String("merchantOrderId", merchantOrderID), slog.String("order_status", order.Status))
	case outcome == OutcomeFailed:
		s.sysAudit(ctx, &owner, "payment.failed", "order", order.PublicCode,
			map[string]any{"reference": reference})
		s.sysAudit(ctx, &owner, "order.cancelled", "order", order.PublicCode,
			map[string]any{"reference": reference, "reason": "payment_failed", "source": "callback"})
	}
	return outcome, nil
}

// redactedCallbackPayload membangun payload ledger TANPA signature.
func redactedCallbackPayload(form url.Values) map[string]string {
	out := make(map[string]string, len(form))
	for k, vs := range form {
		if k == "signature" {
			continue
		}
		if len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	return out
}

// processCallbackTx menjalankan inti callback dalam satu transaksi sistem.
// Mengembalikan (outcome, fulfilled?, lateSuccess?, error). Error transient
// (DB) membuat pemanggil membalas non-200; ledger ikut ter-rollback sehingga
// retry Duitku dapat memproses ulang dengan bersih.
func (s *Service) processCallbackTx(ctx context.Context, order sqlc.Order, eventKey string, payload []byte, st *duitku.TransactionStatus, reference, paymentCode string) (CallbackOutcome, bool, bool, error) {
	tx, err := s.System.Begin(ctx)
	if err != nil {
		return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)

	eventID, err := q.InsertWebhookEvent(ctx, sqlc.InsertWebhookEventParams{
		Gateway:  "duitku",
		EventKey: eventKey,
		Payload:  payload,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Duplikat: event sudah diproses sebelumnya. Tx di-rollback
			// (tidak ada perubahan) dan pemanggil membalas SUCCESS.
			return OutcomeDuplicate, false, false, nil
		}
		return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}

	locked, err := q.LockOrderByID(ctx, order.ID)
	if err != nil {
		return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}
	finish := func(outcome CallbackOutcome, fulfilled, late bool) (CallbackOutcome, bool, bool, error) {
		if err := q.MarkWebhookProcessed(ctx, eventID); err != nil {
			return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
		}
		return outcome, fulfilled, late, nil
	}

	if locked.Status != "pending_payment" {
		// Order sudah final (fulfilled/expired/cancelled/dll.).
		if st.Status == duitku.TxSuccess && locked.Status != "fulfilled" && locked.Status != "paid" {
			// Uang masuk setelah order final non-paid: JANGAN aktivasi senyap.
			return finish(OutcomeLateSuccess, false, true)
		}
		return finish(OutcomeDuplicate, false, false)
	}

	payment, err := q.GetLatestPaymentByOrder(ctx, order.ID)
	if err != nil {
		return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
	}
	switch st.Status {
	case duitku.TxSuccess:
		if err := fulfillLockedOrder(ctx, q, order, payment, reference, paymentCode); err != nil {
			return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
		}
		return finish(OutcomeProcessed, true, false)
	case duitku.TxFailed:
		// Kegagalan final (02): payment gagal DAN order berakhir ke
		// cancelled (QA-PAY-03) — user tidak lagi melihat transaksi yang
		// sudah pasti gagal sebagai "pending" sampai kedaluwarsa 24 jam.
		n, err := q.SetPaymentFailed(ctx, payment.ID)
		if err != nil {
			return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
		}
		if n != 1 {
			return "", false, false, fmt.Errorf("%w: payment order %s tidak dapat ditandai gagal", ErrCallbackTransient, order.PublicCode)
		}
		if n, err := q.CancelOrder(ctx, order.ID); err != nil {
			return "", false, false, fmt.Errorf("%w: %w", ErrCallbackTransient, err)
		} else if n != 1 {
			return "", false, false, fmt.Errorf("%w: order %s tidak dapat dibatalkan", ErrCallbackTransient, order.PublicCode)
		}
		return finish(OutcomeFailed, false, false)
	default: // TxPending — tidak ada perubahan status.
		return finish(OutcomePending, false, false)
	}
}

// fulfillLockedOrder mengeksekusi fulfillment di dalam transaksi yang
// order-nya sudah terkunci: order -> fulfilled + payment -> success +
// undangan draft dibuat & ditautkan (sprint Invitations). Dipakai callback
// & rekonsiliasi (satu jalur, satu penegak). Pembuatan undangan idempoten
// per order (guard invitation_id IS NULL di LinkOrderInvitation).
func fulfillLockedOrder(ctx context.Context, q *sqlc.Queries, order sqlc.Order, payment sqlc.Payment, reference, methodCode string) error {
	if _, err := q.FulfillOrder(ctx, order.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("order %s bukan pending_payment", order.PublicCode)
		}
		return err
	}
	n, err := q.SetPaymentSuccess(ctx, sqlc.SetPaymentSuccessParams{
		ID: payment.ID, GatewayTxID: &reference, MethodCode: &methodCode,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("payment order %s tidak dapat ditandai sukses", order.PublicCode)
	}
	if _, err := invitations.CreateFromOrderTx(ctx, q, order); err != nil {
		return fmt.Errorf("fulfillment order %s: %w", order.PublicCode, err)
	}
	return nil
}

// ---------- Rekonsiliasi (River, tiap 15 menit) ----------

// ReconcileStats adalah ringkasan satu jalan rekonsiliasi.
type ReconcileStats struct {
	CancelledDrafts int
	Expired         int
	Fulfilled       int
	Failed          int
	StillPending    int
	Skipped         int // re-query gagal: dibiarkan untuk jalan berikutnya
}

// Reconcile menutup webhook yang hilang: batalkan draft basi, kedaluwarsakan
// order lewat batas bayar, dan re-query order pending_payment berumur
// >ReconcileMinAge. Berjalan di proses worker (pool sistem).
func (s *Service) Reconcile(ctx context.Context) (ReconcileStats, error) {
	var stats ReconcileStats
	if s.System == nil || s.Duitku == nil || !s.Duitku.Configured() {
		return stats, ErrNotConfigured
	}
	sysQ := sqlc.New(s.System)

	if err := sysQ.CancelStaleDrafts(ctx); err != nil {
		return stats, fmt.Errorf("rekonsiliasi batalkan draft: %w", err)
	}

	// 1. Kedaluwarsa.
	due, err := sysQ.ListDueExpiredOrders(ctx, int32(s.reconcileBatch()))
	if err != nil {
		return stats, fmt.Errorf("rekonsiliasi daftar kedaluwarsa: %w", err)
	}
	for _, o := range due {
		if err := s.expireOne(ctx, o); err != nil {
			s.log().ErrorContext(ctx, "rekonsiliasi gagal kedaluwarsakan order",
				slog.String("order", o.PublicCode), slog.Any("error", err))
			stats.Skipped++
			continue
		}
		stats.Expired++
	}

	// 2. Re-query pending lama.
	pending, err := sysQ.ListPendingOrdersForReconcile(ctx, int32(s.reconcileBatch()))
	if err != nil {
		return stats, fmt.Errorf("rekonsiliasi daftar pending: %w", err)
	}
	for _, o := range pending {
		outcome, err := s.reconcileOne(ctx, o)
		if err != nil {
			s.log().WarnContext(ctx, "rekonsiliasi order dilewati",
				slog.String("order", o.PublicCode), slog.Any("error", err))
			stats.Skipped++
			continue
		}
		switch outcome {
		case OutcomeProcessed:
			stats.Fulfilled++
		case OutcomeFailed:
			stats.Failed++
		default:
			stats.StillPending++
		}
	}
	return stats, nil
}

func (s *Service) expireOne(ctx context.Context, o sqlc.Order) error {
	tx, err := s.System.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)
	if _, err := q.LockOrderByID(ctx, o.ID); err != nil {
		return err
	}
	n, err := q.ExpireOrder(ctx, o.ID)
	if err != nil {
		return err
	}
	if n != 1 {
		return nil // sudah berubah status oleh jalur lain — bukan error
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.sysAudit(ctx, &o.UserID, "order.expired", "order", o.PublicCode, nil)
	return nil
}

// reconcileOne me-re-query satu order pending dan menerapkan hasilnya.
// Mengembalikan outcome (Processed/Failed/Pending) atau error transient.
func (s *Service) reconcileOne(ctx context.Context, o sqlc.Order) (CallbackOutcome, error) {
	st, err := s.Duitku.GetTransactionStatus(ctx, o.PublicCode)
	if err != nil {
		return "", err
	}
	if st.Amount != o.AmountIdr {
		s.sysAudit(ctx, &o.UserID, "payment.callback.amount_mismatch", "order", o.PublicCode,
			map[string]any{"expected_idr": o.AmountIdr, "got_idr": st.Amount, "source": "reconcile"})
		return "", fmt.Errorf("nominal re-query tidak cocok dengan order %s", o.PublicCode)
	}
	switch st.Status {
	case duitku.TxPending:
		return OutcomePending, nil
	case duitku.TxFailed:
		tx, err := s.System.Begin(ctx)
		if err != nil {
			return "", err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		q := sqlc.New(tx)
		if _, err := q.LockOrderByID(ctx, o.ID); err != nil {
			return "", err
		}
		payment, err := q.GetLatestPaymentByOrder(ctx, o.ID)
		if err != nil {
			return "", err
		}
		n, err := q.SetPaymentFailed(ctx, payment.ID)
		if err != nil {
			return "", err
		}
		if n != 1 {
			return "", fmt.Errorf("payment order %s tidak dapat ditandai gagal", o.PublicCode)
		}
		if n, err := q.CancelOrder(ctx, o.ID); err != nil {
			return "", err
		} else if n != 1 {
			return "", fmt.Errorf("order %s tidak dapat dibatalkan", o.PublicCode)
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		s.sysAudit(ctx, &o.UserID, "payment.failed", "order", o.PublicCode,
			map[string]any{"reference": st.Reference, "source": "reconcile"})
		s.sysAudit(ctx, &o.UserID, "order.cancelled", "order", o.PublicCode,
			map[string]any{"reference": st.Reference, "reason": "payment_failed", "source": "reconcile"})
		return OutcomeFailed, nil
	default: // TxSuccess
		tx, err := s.System.Begin(ctx)
		if err != nil {
			return "", err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		q := sqlc.New(tx)
		locked, err := q.LockOrderByID(ctx, o.ID)
		if err != nil {
			return "", err
		}
		if locked.Status != "pending_payment" {
			_ = tx.Rollback(ctx)
			return OutcomeDuplicate, nil
		}
		payment, err := q.GetLatestPaymentByOrder(ctx, o.ID)
		if err != nil {
			return "", err
		}
		// Catat jejak rekonsiliasi di ledger (kunci beda dari callback agar
		// callback yang datang belakangan tidak salah dianggap duplikat).
		eventKey := "reconcile:" + o.PublicCode + ":" + st.StatusCode
		payload, _ := json.Marshal(map[string]any{
			"source": "reconcile", "statusCode": st.StatusCode, "reference": st.Reference,
		})
		if _, err := q.InsertWebhookEvent(ctx, sqlc.InsertWebhookEventParams{
			Gateway: "duitku", EventKey: eventKey, Payload: payload,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		if err := fulfillLockedOrder(ctx, q, o, payment, st.Reference, ""); err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		s.sysAudit(ctx, &o.UserID, "order.fulfilled", "order", o.PublicCode,
			map[string]any{"reference": st.Reference, "amount_idr": o.AmountIdr, "source": "reconcile"})
		return OutcomeProcessed, nil
	}
}

// ---------- util ----------

func (s *Service) auditAPI(ctx context.Context, actor *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if s.Audit == nil {
		return
	}
	s.Audit.Log(ctx, audit.Event{ActorUserID: actor, Action: action, TargetType: targetType, TargetID: targetID, Metadata: meta})
}

func (s *Service) sysAudit(ctx context.Context, actor *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if s.SysAudit == nil {
		return
	}
	s.SysAudit.Log(ctx, audit.Event{ActorUserID: actor, Action: action, TargetType: targetType, TargetID: targetID, Metadata: meta})
}

// isUniqueViolation mendeteksi pelanggaran unique constraint pgx (SQLSTATE
// 23505) lewat kode terstruktur pgconn.PgError — bukan substring pada pesan
// error (QA-PAY-05). errors.As menembus pembungkus fmt.Errorf %w.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
