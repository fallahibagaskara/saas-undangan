// Package admin menyediakan Panel Admin minimal (PRD-v2 §5.2): daftar & detail
// user, buka suspensi WA, daftar audit log, statistik platform, dan aksi order
// empat mata (refund / aktivasi manual).
//
// Semua baca/tulis admin berjalan lewat pool SISTEM (saas_worker) — bukan
// konteks tenant api — karena admin memang membaca lintas tenant untuk
// dukungan. Penjaganya ada dua lapis di handler: peran (admin untuk mutasi,
// admin/support untuk baca) + sesi yang sudah menyelesaikan 2FA TOTP.
// Tanpa pool sistem, layanan mengembalikan 503 fail-closed.
package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/invitations"
)

// ErrUnavailable: layanan admin nonaktif (pool sistem belum dikonfigurasi).
var ErrUnavailable = errors.New("admin nonaktif: pool sistem belum dikonfigurasi")

// ErrNotSuspended: user tidak sedang tersuspensi WA.
var ErrNotSuspended = errors.New("user tidak sedang tersuspensi WA")

// ErrSelfApproval: pengaju tidak boleh menyetujui/menolak aksinya sendiri.
var ErrSelfApproval = errors.New("pengaju tidak boleh memutuskan aksinya sendiri (four-eyes)")

// ErrActionNotPending: aksi sudah diputuskan.
var ErrActionNotPending = errors.New("aksi sudah diputuskan sebelumnya")

// ErrWrongOrderState: status order tidak memungkinkan eksekusi ini.
var ErrWrongOrderState = errors.New("status order tidak memungkinkan eksekusi ini")

// ErrNoSuccessfulPayment: tidak ada pembayaran sukses untuk order ini.
var ErrNoSuccessfulPayment = errors.New("tidak ada pembayaran sukses untuk order ini")

type Service struct {
	Pool       *pgxpool.Pool // pool API (hanya dipakai audit writer via Audit)
	SystemPool *pgxpool.Pool // pool worker — semua baca/tulis admin
	Audit      *audit.Writer
	Logger     *slog.Logger
}

func (s *Service) sys() (*sqlc.Queries, error) {
	if s.SystemPool == nil {
		return nil, ErrUnavailable
	}
	return sqlc.New(s.SystemPool), nil
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

func (s *Service) audit(ctx context.Context, actor uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if s.Audit == nil {
		return
	}
	m := auth.MetaFrom(ctx)
	s.Audit.Log(ctx, audit.Event{
		ActorUserID: &actor, Action: action, TargetType: targetType,
		TargetID: targetID, IP: m.IP, Metadata: meta,
	})
}

// ---------- Pengguna ----------

type UserRow struct {
	ID            uuid.UUID  `json:"id"`
	Email         *string    `json:"email,omitempty"`
	Phone         *string    `json:"phone,omitempty"`
	DisplayName   string     `json:"display_name"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	WASuspendedAt *time.Time `json:"wa_suspended_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toUserRow(u sqlc.GetUserAdminByIDRow) UserRow {
	return UserRow{
		ID: u.ID, Email: u.Email, Phone: u.PhoneE164, DisplayName: u.DisplayName,
		Role: u.Role, Status: u.Status, WASuspendedAt: u.WaSuspendedAt, CreatedAt: u.CreatedAt,
	}
}

// ListUsers mengembalikan halaman user + total keseluruhan (paginasi benar).
func (s *Service) ListUsers(ctx context.Context, q string, limit, offset int32) ([]UserRow, int64, error) {
	queries, err := s.sys()
	if err != nil {
		return nil, 0, err
	}
	total, err := queries.CountUsersAdmin(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	rows, err := queries.ListUsersAdmin(ctx, sqlc.ListUsersAdminParams{
		Column1: q, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]UserRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserRow{
			ID: r.ID, Email: r.Email, Phone: r.PhoneE164, DisplayName: r.DisplayName,
			Role: r.Role, Status: r.Status, WASuspendedAt: r.WaSuspendedAt, CreatedAt: r.CreatedAt,
		})
	}
	return out, total, nil
}

type UserDetail struct {
	User             UserRow           `json:"user"`
	Orders           []sqlc.Order      `json:"orders"`
	OrdersTotal      int64             `json:"orders_total"`
	Invitations      []sqlc.Invitation `json:"invitations"`
	InvitationsTotal int64             `json:"invitations_total"`
	BlastsTotal      int64             `json:"blasts_total"`
	BlastSentTotal   int64             `json:"blast_sent_total"`
}

// GetUserDetail merangkum akun user untuk dukungan: profil + 10 order &
// undangan terbaru + hitungan blast. Tanpa data sensitif (tidak ada
// password_hash / totp_secret / token mentah di respons mana pun).
func (s *Service) GetUserDetail(ctx context.Context, userID uuid.UUID) (*UserDetail, error) {
	queries, err := s.sys()
	if err != nil {
		return nil, err
	}
	u, err := queries.GetUserAdminByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("user tidak ditemukan")
		}
		return nil, err
	}
	orders, err := queries.ListUserOrdersAdmin(ctx, sqlc.ListUserOrdersAdminParams{
		UserID: userID, Limit: 10, Offset: 0,
	})
	if err != nil {
		return nil, err
	}
	ordersTotal, err := queries.CountOrdersByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	invs, err := queries.ListUserInvitationsAdmin(ctx, sqlc.ListUserInvitationsAdminParams{
		OwnerID: userID, Limit: 10, Offset: 0,
	})
	if err != nil {
		return nil, err
	}
	invsTotal, err := queries.CountInvitationsByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	blastsTotal, err := queries.CountBlastsByOwnerAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	sentTotal, err := queries.SumSentByOwnerAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &UserDetail{
		User:             toUserRow(u),
		Orders:           orders,
		OrdersTotal:      ordersTotal,
		Invitations:      invs,
		InvitationsTotal: invsTotal,
		BlastsTotal:      blastsTotal,
		BlastSentTotal:   sentTotal,
	}, nil
}

// UnsuspendWA membuka suspensi WA user (mis. setelah masalah template /
// pembayaran diselesaikan). Audit: admin.wa.unsuspended.
func (s *Service) UnsuspendWA(ctx context.Context, adminID, userID uuid.UUID) error {
	queries, err := s.sys()
	if err != nil {
		return err
	}
	n, err := queries.ClearUserWASuspended(ctx, userID)
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotSuspended
	}
	s.audit(ctx, adminID, "admin.wa.unsuspended", "user", userID.String(), nil)
	return nil
}

// ---------- Audit log & statistik ----------

type AuditRow struct {
	ID          int64     `json:"id"`
	ActorUserID *string   `json:"actor_user_id,omitempty"`
	Action      string    `json:"action"`
	TargetType  string    `json:"target_type"`
	TargetID    string    `json:"target_id"`
	IP          *string   `json:"ip,omitempty"`
	Metadata    []byte    `json:"metadata,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// ListAuditLogs mengembalikan entri audit terbaru dulu. Filter action persis
// (string kosong = semua) dan actor (uuid string kosong = semua).
func (s *Service) ListAuditLogs(ctx context.Context, action, actor string, limit, offset int32) ([]AuditRow, int64, error) {
	queries, err := s.sys()
	if err != nil {
		return nil, 0, err
	}
	total, err := queries.CountAuditLogsAdmin(ctx, sqlc.CountAuditLogsAdminParams{
		Column1: action, Column2: actor,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := queries.ListAuditLogsAdmin(ctx, sqlc.ListAuditLogsAdminParams{
		Column1: action, Column2: actor, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]AuditRow, 0, len(rows))
	for _, r := range rows {
		var actorStr *string
		if r.ActorUserID.Valid {
			v := uuid.UUID(r.ActorUserID.Bytes).String()
			actorStr = &v
		}
		var ipStr *string
		if r.Ip != nil {
			v := r.Ip.String()
			ipStr = &v
		}
		out = append(out, AuditRow{
			ID: r.ID, ActorUserID: actorStr, Action: r.Action,
			TargetType: r.TargetType, TargetID: r.TargetID,
			IP: ipStr, Metadata: r.Metadata, CreatedAt: r.CreatedAt,
		})
	}
	return out, total, nil
}

type Stats struct {
	UsersTotal           int64 `json:"users_total"`
	PaidOrders           int64 `json:"paid_orders"`
	PublishedInvitations int64 `json:"published_invitations"`
	BlastMessagesSent    int64 `json:"blast_messages_sent"`
	PendingOrderActions  int64 `json:"pending_order_actions"`
}

// Stats merangkum angka platform tanpa data sensitif.
func (s *Service) Stats(ctx context.Context) (*Stats, error) {
	queries, err := s.sys()
	if err != nil {
		return nil, err
	}
	users, err := queries.CountAllUsers(ctx)
	if err != nil {
		return nil, err
	}
	paid, err := queries.CountPaidOrders(ctx)
	if err != nil {
		return nil, err
	}
	published, err := queries.CountPublishedInvitations(ctx)
	if err != nil {
		return nil, err
	}
	sent, err := queries.CountSentRecipients(ctx)
	if err != nil {
		return nil, err
	}
	pending, err := queries.CountOrderActions(ctx, "pending")
	if err != nil {
		return nil, err
	}
	return &Stats{
		UsersTotal: users, PaidOrders: paid,
		PublishedInvitations: published, BlastMessagesSent: sent,
		PendingOrderActions: pending,
	}, nil
}

// ---------- Aksi order empat mata ----------

func (s *Service) RequestOrderAction(ctx context.Context, adminID, orderID uuid.UUID, kind, reason string) (sqlc.AdminOrderAction, error) {
	if kind != "refund" && kind != "manual_activate" {
		return sqlc.AdminOrderAction{}, fmt.Errorf("jenis aksi tidak dikenal: %s", kind)
	}
	if s.SystemPool == nil {
		return sqlc.AdminOrderAction{}, ErrUnavailable
	}
	q := sqlc.New(s.SystemPool)
	order, err := q.GetOrderByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.AdminOrderAction{}, fmt.Errorf("order tidak ditemukan")
		}
		return sqlc.AdminOrderAction{}, err
	}
	action, err := q.CreateOrderAction(ctx, sqlc.CreateOrderActionParams{
		Kind: kind, OrderID: orderID, RequestedBy: adminID, Reason: reason,
	})
	if err != nil {
		// Index unik parsial (order_id, kind) WHERE pending — pengajuan
		// ganda untuk order + jenis yang sama ditolak di level DB.
		if isUniqueViolation(err) {
			return sqlc.AdminOrderAction{}, fmt.Errorf("sudah ada pengajuan %s yang masih pending untuk order ini", kind)
		}
		return sqlc.AdminOrderAction{}, err
	}
	s.audit(ctx, adminID, "admin.order_action.requested", "order", order.PublicCode,
		map[string]any{"kind": kind, "action_id": action.ID.String()})
	return action, nil
}

func (s *Service) ListOrderActions(ctx context.Context, status string, limit, offset int32) ([]sqlc.AdminOrderAction, int64, error) {
	queries, err := s.sys()
	if err != nil {
		return nil, 0, err
	}
	total, err := queries.CountOrderActions(ctx, status)
	if err != nil {
		return nil, 0, err
	}
	rows, err := queries.ListOrderActions(ctx, sqlc.ListOrderActionsParams{
		Column1: status, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// DecideOrderAction menyetujui (dan mengeksekusi) atau menolak sebuah aksi.
// approve=true mengeksekusi aksi DALAM transaksi yang sama dengan penanda
// executed — tidak ada jendela di mana aksi "disetujui tapi belum dieksekusi".
// approve=false hanya menandai rejected. Pemutus wajib berbeda dari pengaju.
func (s *Service) DecideOrderAction(ctx context.Context, adminID, actionID uuid.UUID, approve bool, note string) (sqlc.AdminOrderAction, error) {
	if s.SystemPool == nil {
		return sqlc.AdminOrderAction{}, ErrUnavailable
	}
	tx, err := s.SystemPool.Begin(ctx)
	if err != nil {
		return sqlc.AdminOrderAction{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)

	action, err := q.LockOrderActionByID(ctx, actionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.AdminOrderAction{}, fmt.Errorf("aksi tidak ditemukan")
		}
		return sqlc.AdminOrderAction{}, err
	}
	if action.Status != "pending" {
		return sqlc.AdminOrderAction{}, ErrActionNotPending
	}
	if action.RequestedBy == adminID {
		return sqlc.AdminOrderAction{}, ErrSelfApproval
	}
	order, err := q.LockOrderByID(ctx, action.OrderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.AdminOrderAction{}, fmt.Errorf("order tidak ditemukan")
		}
		return sqlc.AdminOrderAction{}, err
	}

	execNote := note
	if approve {
		switch action.Kind {
		case "refund":
			execNote, err = s.executeRefund(ctx, q, order)
		case "manual_activate":
			execNote, err = s.executeManualActivation(ctx, q, order)
		default:
			err = fmt.Errorf("jenis aksi tidak dikenal: %s", action.Kind)
		}
		if err != nil {
			return sqlc.AdminOrderAction{}, err
		}
		if n, err := q.UpdateOrderActionExecuted(ctx, sqlc.UpdateOrderActionExecutedParams{
			ID: actionID, ApprovedBy: pgtype.UUID{Bytes: adminID, Valid: true}, ExecutionNote: &execNote,
		}); err != nil || n != 1 {
			if err == nil {
				err = fmt.Errorf("aksi tidak dapat ditandai executed")
			}
			return sqlc.AdminOrderAction{}, err
		}
	} else {
		if n, err := q.UpdateOrderActionRejected(ctx, sqlc.UpdateOrderActionRejectedParams{
			ID: actionID, ApprovedBy: pgtype.UUID{Bytes: adminID, Valid: true}, ExecutionNote: &execNote,
		}); err != nil || n != 1 {
			if err == nil {
				err = fmt.Errorf("aksi tidak dapat ditandai rejected")
			}
			return sqlc.AdminOrderAction{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return sqlc.AdminOrderAction{}, err
	}
	updated, err := sqlc.New(s.SystemPool).GetOrderActionByID(ctx, actionID)
	if err != nil {
		return sqlc.AdminOrderAction{}, err
	}
	verb := "rejected"
	if approve {
		verb = "executed"
	}
	s.audit(ctx, adminID, "admin.order_action."+verb, "order", order.PublicCode,
		map[string]any{"kind": action.Kind, "action_id": action.ID.String()})
	return updated, nil
}

// isUniqueViolation mendeteksi pelanggaran constraint unik lewat kode error
// Postgres (bukan substring pesan — pola QA-PAY-05).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// executeRefund: fulfilled/paid -> refunded + pembayaran sukses -> refunded
// + undangan terbit ditangguhkan. Dijalankan di dalam transaksi pemutus.
func (s *Service) executeRefund(ctx context.Context, q *sqlc.Queries, order sqlc.Order) (string, error) {
	if order.Status != "fulfilled" && order.Status != "paid" {
		return "", ErrWrongOrderState
	}
	payment, err := q.GetLatestPaymentByOrder(ctx, order.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNoSuccessfulPayment
		}
		return "", err
	}
	if payment.Status != "success" {
		return "", ErrNoSuccessfulPayment
	}
	if n, err := q.RefundOrder(ctx, order.ID); err != nil || n != 1 {
		if err == nil {
			err = ErrWrongOrderState
		}
		return "", err
	}
	if n, err := q.SetPaymentRefunded(ctx, payment.ID); err != nil || n != 1 {
		if err == nil {
			err = fmt.Errorf("pembayaran tidak dapat ditandai refund")
		}
		return "", err
	}
	suspended := false
	if order.InvitationID.Valid {
		if n, err := q.SuspendInvitationByID(ctx, order.InvitationID.Bytes); err != nil {
			return "", err
		} else if n == 1 {
			suspended = true
		}
	}
	note := fmt.Sprintf("order %s refund: pembayaran %s ditandai refund", order.PublicCode, payment.ID)
	if suspended {
		note += "; undangan terbit ditangguhkan"
	}
	return note, nil
}

// executeManualActivation: expired -> fulfilled (late success: pembayaran
// sudah sukses tapi order kedaluwarsa sebelum callback memprosesnya) +
// undangan dibuat dari order (pola fulfillment normal).
func (s *Service) executeManualActivation(ctx context.Context, q *sqlc.Queries, order sqlc.Order) (string, error) {
	if order.Status != "expired" {
		return "", ErrWrongOrderState
	}
	payment, err := q.GetLatestPaymentByOrder(ctx, order.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNoSuccessfulPayment
		}
		return "", err
	}
	if payment.Status != "success" {
		return "", ErrNoSuccessfulPayment
	}
	fulfilled, err := q.FulfillExpiredOrder(ctx, order.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrWrongOrderState
		}
		return "", err
	}
	inv, err := invitations.CreateFromOrderTx(ctx, q, fulfilled)
	if err != nil {
		return "", fmt.Errorf("buat undangan dari order: %w", err)
	}
	return fmt.Sprintf("order %s diaktivasi manual: undangan %s dibuat", order.PublicCode, inv.ID), nil
}
