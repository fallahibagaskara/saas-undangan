// Handler HTTP Panel Admin minimal (PRD-v2 §5.2).
//
// Gate akses (dua lapis, ditegakkan di setiap handler):
//  1. Peran: baca (GET) boleh admin & support; mutasi (POST) hanya admin.
//  2. 2FA: sesi harus sudah menyelesaikan TOTP (Info.TOTPVerified). Admin/
//     support tanpa 2FA aktif atau tanpa langkah kedua mendapat 403 dengan
//     pesan yang menjelaskan langkah yang harus dilakukan.
package admin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

type Handlers struct {
	Svc *Service
}

// requireAdmin memeriksa sesi + peran + 2FA. write=true berarti mutasi
// (hanya admin); write=false berarti baca (admin & support).
func (h *Handlers) requireAdmin(ctx context.Context, write bool) (auth.Info, error) {
	info, ok := auth.InfoFrom(ctx)
	if !ok {
		return auth.Info{}, huma.Error401Unauthorized("belum login")
	}
	if write {
		if info.Role != "admin" {
			return auth.Info{}, huma.Error403Forbidden("hanya admin")
		}
	} else if info.Role != "admin" && info.Role != "support" {
		return auth.Info{}, huma.Error403Forbidden("hanya admin/support")
	}
	if !info.TOTPVerified {
		return auth.Info{}, huma.Error403Forbidden("2FA belum diselesaikan — verifikasi TOTP dulu (atau aktifkan TOTP bila belum)")
	}
	return info, nil
}

func (h *Handlers) errStatus(err error) error {
	switch {
	case errors.Is(err, ErrUnavailable):
		return huma.Error503ServiceUnavailable(err.Error())
	case errors.Is(err, ErrSelfApproval):
		return huma.Error403Forbidden(err.Error())
	case errors.Is(err, ErrActionNotPending), errors.Is(err, ErrNotSuspended):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, ErrWrongOrderState), errors.Is(err, ErrNoSuccessfulPayment):
		return huma.Error422UnprocessableEntity(err.Error())
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "tidak ditemukan"):
		return huma.Error404NotFound(msg)
	case strings.Contains(msg, "sudah ada pengajuan"):
		return huma.Error409Conflict(msg)
	default:
		return huma.Error400BadRequest(msg)
	}
}

func clampLimit(v int32) int32 {
	if v <= 0 {
		return 20
	}
	if v > 100 {
		return 100
	}
	return v
}

func parseUUID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, huma.Error400BadRequest("id tidak valid")
	}
	return id, nil
}

// ---------- registrasi ----------

func (h *Handlers) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "admin-list-users", Method: "GET", Path: "/v1/admin/users",
		Summary: "Daftar user (admin/support, 2FA wajib)", Tags: []string{"admin"},
	}, h.listUsers)
	huma.Register(api, huma.Operation{
		OperationID: "admin-get-user", Method: "GET", Path: "/v1/admin/users/{id}",
		Summary: "Detail user + order & undangan (admin/support, 2FA wajib)", Tags: []string{"admin"},
	}, h.getUser)
	huma.Register(api, huma.Operation{
		OperationID: "admin-wa-unsuspend", Method: "POST", Path: "/v1/admin/users/{id}/wa-unsuspend",
		Summary: "Buka suspensi WA user (admin, 2FA wajib)", Tags: []string{"admin"},
	}, h.unsuspendWA)
	huma.Register(api, huma.Operation{
		OperationID: "admin-list-audit-logs", Method: "GET", Path: "/v1/admin/audit-logs",
		Summary: "Daftar audit log (admin/support, 2FA wajib)", Tags: []string{"admin"},
	}, h.listAuditLogs)
	huma.Register(api, huma.Operation{
		OperationID: "admin-stats", Method: "GET", Path: "/v1/admin/stats",
		Summary: "Statistik platform (admin/support, 2FA wajib)", Tags: []string{"admin"},
	}, h.stats)
	huma.Register(api, huma.Operation{
		OperationID: "admin-request-order-action", Method: "POST", Path: "/v1/admin/orders/{id}/request-action",
		Summary: "Ajukan refund / aktivasi manual (admin, 2FA wajib — butuh persetujuan admin lain)", Tags: []string{"admin"},
	}, h.requestOrderAction)
	huma.Register(api, huma.Operation{
		OperationID: "admin-list-order-actions", Method: "GET", Path: "/v1/admin/order-actions",
		Summary: "Daftar aksi order empat mata (admin/support, 2FA wajib)", Tags: []string{"admin"},
	}, h.listOrderActions)
	huma.Register(api, huma.Operation{
		OperationID: "admin-decide-order-action", Method: "POST", Path: "/v1/admin/order-actions/{id}/decide",
		Summary: "Setujui (dan eksekusi) atau tolak aksi order (admin lain, 2FA wajib)", Tags: []string{"admin"},
	}, h.decideOrderAction)
}

// ---------- DTO ----------

// Limit/Offset dideklarasikan SEJAJAR di tiap input struct (bukan struct
// tertanam) — huma tidak me-bind field dari struct tertanam (QA-ADM-01:
// limit/offset diabaikan di semua endpoint list admin). Pola sama dengan
// endpoint list lain (orders, invitations, blast).
type listUsersInput struct {
	Limit  int32  `query:"limit" default:"20" maximum:"100"`
	Offset int32  `query:"offset" default:"0" minimum:"0"`
	Q      string `query:"q" maxLength:"100"`
}

type listUsersOutput struct {
	Body struct {
		Items []UserRow `json:"items"`
		Total int64     `json:"total"`
	}
}

type userIDInput struct {
	ID string `path:"id"`
}

// DTO ringkas untuk detail user — TIDAK memakai model sqlc langsung (hindari
// pgtype di skema OpenAPI + jangan bocorkan kolom internal seperti snapshot).
type orderSummaryDTO struct {
	ID         string     `json:"id"`
	PublicCode string     `json:"public_code"`
	AmountIdr  int64      `json:"amount_idr"`
	Status     string     `json:"status"`
	PaidAt     *time.Time `json:"paid_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type invitationSummaryDTO struct {
	ID             string    `json:"id"`
	Slug           string    `json:"slug"`
	Status         string    `json:"status"`
	Title          string    `json:"title"`
	CurrentVersion int32     `json:"current_version"`
	CreatedAt      time.Time `json:"created_at"`
}

type userDetailDTO struct {
	User             UserRow                `json:"user"`
	Orders           []orderSummaryDTO      `json:"orders"`
	OrdersTotal      int64                  `json:"orders_total"`
	Invitations      []invitationSummaryDTO `json:"invitations"`
	InvitationsTotal int64                  `json:"invitations_total"`
	BlastsTotal      int64                  `json:"blasts_total"`
	BlastSentTotal   int64                  `json:"blast_sent_total"`
}

func toUserDetailDTO(d *UserDetail) userDetailDTO {
	orders := make([]orderSummaryDTO, 0, len(d.Orders))
	for _, o := range d.Orders {
		orders = append(orders, orderSummaryDTO{
			ID: o.ID.String(), PublicCode: o.PublicCode, AmountIdr: o.AmountIdr,
			Status: o.Status, PaidAt: o.PaidAt, CreatedAt: o.CreatedAt,
		})
	}
	invs := make([]invitationSummaryDTO, 0, len(d.Invitations))
	for _, v := range d.Invitations {
		invs = append(invs, invitationSummaryDTO{
			ID: v.ID.String(), Slug: v.Slug, Status: v.Status, Title: v.Title,
			CurrentVersion: v.CurrentVersion, CreatedAt: v.CreatedAt,
		})
	}
	return userDetailDTO{
		User: d.User, Orders: orders, OrdersTotal: d.OrdersTotal,
		Invitations: invs, InvitationsTotal: d.InvitationsTotal,
		BlastsTotal: d.BlastsTotal, BlastSentTotal: d.BlastSentTotal,
	}
}

type userDetailOutput struct {
	Body userDetailDTO
}

type listAuditLogsInput struct {
	Limit  int32  `query:"limit" default:"20" maximum:"100"`
	Offset int32  `query:"offset" default:"0" minimum:"0"`
	Action string `query:"action" maxLength:"100"`
	Actor  string `query:"actor" maxLength:"36"`
}

type listAuditLogsOutput struct {
	Body struct {
		Items []AuditRow `json:"items"`
		Total int64      `json:"total"`
	}
}

type statsOutput struct {
	Body Stats
}

type requestOrderActionInput struct {
	ID   string `path:"id"`
	Body struct {
		Kind   string `json:"kind" enum:"refund,manual_activate"`
		Reason string `json:"reason" minLength:"1" maxLength:"500"`
	}
}

type orderActionDTO struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	OrderID       string     `json:"order_id"`
	RequestedBy   string     `json:"requested_by"`
	Reason        string     `json:"reason"`
	Status        string     `json:"status"`
	ApprovedBy    *string    `json:"approved_by,omitempty"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	ExecutionNote *string    `json:"execution_note,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toOrderActionDTO(a sqlc.AdminOrderAction) orderActionDTO {
	d := orderActionDTO{
		ID: a.ID.String(), Kind: a.Kind, OrderID: a.OrderID.String(),
		RequestedBy: a.RequestedBy.String(), Reason: a.Reason, Status: a.Status,
		DecidedAt: a.DecidedAt, ExecutionNote: a.ExecutionNote,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
	if a.ApprovedBy.Valid {
		v := uuid.UUID(a.ApprovedBy.Bytes).String()
		d.ApprovedBy = &v
	}
	return d
}

type orderActionOutput struct {
	Body orderActionDTO
}

type listOrderActionsInput struct {
	Limit  int32 `query:"limit" default:"20" maximum:"100"`
	Offset int32 `query:"offset" default:"0" minimum:"0"`
	// Status difilter manual di handler ("" = semua) agar nilai kosong tidak
	// ditolak validator enum huma.
	Status string `query:"status" maxLength:"20"`
}

type listOrderActionsOutput struct {
	Body struct {
		Items []orderActionDTO `json:"items"`
		Total int64            `json:"total"`
	}
}

type decideOrderActionInput struct {
	ID   string `path:"id"`
	Body struct {
		Approve bool    `json:"approve"`
		Note    *string `json:"note,omitempty" maxLength:"500"`
	}
}

// ---------- handler ----------

func (h *Handlers) listUsers(ctx context.Context, in *listUsersInput) (*listUsersOutput, error) {
	if _, err := h.requireAdmin(ctx, false); err != nil {
		return nil, err
	}
	items, total, err := h.Svc.ListUsers(ctx, in.Q, clampLimit(in.Limit), in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &listUsersOutput{}
	out.Body.Items = items
	out.Body.Total = total
	return out, nil
}

func (h *Handlers) getUser(ctx context.Context, in *userIDInput) (*userDetailOutput, error) {
	if _, err := h.requireAdmin(ctx, false); err != nil {
		return nil, err
	}
	id, err := parseUUID(in.ID)
	if err != nil {
		return nil, err
	}
	detail, err := h.Svc.GetUserDetail(ctx, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &userDetailOutput{Body: toUserDetailDTO(detail)}, nil
}

func (h *Handlers) unsuspendWA(ctx context.Context, in *userIDInput) (*okOutput, error) {
	info, err := h.requireAdmin(ctx, true)
	if err != nil {
		return nil, err
	}
	id, err := parseUUID(in.ID)
	if err != nil {
		return nil, err
	}
	if err := h.Svc.UnsuspendWA(ctx, info.UserID, id); err != nil {
		return nil, h.errStatus(err)
	}
	out := &okOutput{}
	out.Body.OK = true
	return out, nil
}

func (h *Handlers) listAuditLogs(ctx context.Context, in *listAuditLogsInput) (*listAuditLogsOutput, error) {
	if _, err := h.requireAdmin(ctx, false); err != nil {
		return nil, err
	}
	if in.Actor != "" {
		if _, err := uuid.Parse(in.Actor); err != nil {
			return nil, huma.Error400BadRequest("actor bukan uuid")
		}
	}
	items, total, err := h.Svc.ListAuditLogs(ctx, in.Action, in.Actor, clampLimit(in.Limit), in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &listAuditLogsOutput{}
	out.Body.Items = items
	out.Body.Total = total
	return out, nil
}

func (h *Handlers) stats(ctx context.Context, _ *struct{}) (*statsOutput, error) {
	if _, err := h.requireAdmin(ctx, false); err != nil {
		return nil, err
	}
	st, err := h.Svc.Stats(ctx)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &statsOutput{Body: *st}, nil
}

func (h *Handlers) requestOrderAction(ctx context.Context, in *requestOrderActionInput) (*orderActionOutput, error) {
	info, err := h.requireAdmin(ctx, true)
	if err != nil {
		return nil, err
	}
	id, err := parseUUID(in.ID)
	if err != nil {
		return nil, err
	}
	action, err := h.Svc.RequestOrderAction(ctx, info.UserID, id, in.Body.Kind, in.Body.Reason)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &orderActionOutput{Body: toOrderActionDTO(action)}, nil
}

func (h *Handlers) listOrderActions(ctx context.Context, in *listOrderActionsInput) (*listOrderActionsOutput, error) {
	if _, err := h.requireAdmin(ctx, false); err != nil {
		return nil, err
	}
	switch in.Status {
	case "", "pending", "executed", "rejected":
	default:
		return nil, huma.Error400BadRequest("status tidak dikenal")
	}
	items, total, err := h.Svc.ListOrderActions(ctx, in.Status, clampLimit(in.Limit), in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &listOrderActionsOutput{}
	out.Body.Items = make([]orderActionDTO, 0, len(items))
	for _, a := range items {
		out.Body.Items = append(out.Body.Items, toOrderActionDTO(a))
	}
	out.Body.Total = total
	return out, nil
}

func (h *Handlers) decideOrderAction(ctx context.Context, in *decideOrderActionInput) (*orderActionOutput, error) {
	info, err := h.requireAdmin(ctx, true)
	if err != nil {
		return nil, err
	}
	id, err := parseUUID(in.ID)
	if err != nil {
		return nil, err
	}
	note := ""
	if in.Body.Note != nil {
		note = *in.Body.Note
	}
	action, err := h.Svc.DecideOrderAction(ctx, info.UserID, id, in.Body.Approve, note)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &orderActionOutput{Body: toOrderActionDTO(action)}, nil
}

// okOutput adalah respons {ok:true} generik (bentuk sama dengan okOutput
// di paket auth — huma butuh field Body agar respons punya body JSON).
type okOutput struct {
	Body struct {
		OK bool `json:"ok"`
	}
}
