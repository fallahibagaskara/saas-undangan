// Handler HTTP untuk order & pembayaran (huma v2) + callback Duitku mentah.
//
// Callback Duitku TIDAK memakai huma: ia adalah POST form-urlencoded
// server-to-server (bukan JSON), tanpa sesi, dan dilindungi signature —
// bukan Origin/Content-Type browser. Karena itu ia dikecualikan dari
// originCheck di middleware (lihat internal/httpapi/middleware.go) dan
// didaftarkan langsung di chi.
package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// Handlers membungkus Service untuk huma.
type Handlers struct {
	Svc *Service
}

// Register mendaftarkan endpoint order/paket ke API huma.
func (h *Handlers) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-packages",
		Method:      http.MethodGet,
		Path:        "/v1/packages",
		Summary:     "Daftar paket aktif",
	}, h.listPackages)
	huma.Register(api, huma.Operation{
		OperationID: "create-order",
		Method:      http.MethodPost,
		Path:        "/v1/orders",
		Summary:     "Buat order + transaksi POP Duitku",
	}, h.createOrder)
	huma.Register(api, huma.Operation{
		OperationID: "list-orders",
		Method:      http.MethodGet,
		Path:        "/v1/orders",
		Summary:     "Riwayat order milik user",
	}, h.listOrders)
	huma.Register(api, huma.Operation{
		OperationID: "get-order",
		Method:      http.MethodGet,
		Path:        "/v1/orders/{id}",
		Summary:     "Status satu order milik user",
	}, h.getOrder)
}

// ---------- DTO ----------

type packageDTO struct {
	ID               uuid.UUID       `json:"id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	PriceIdr         int64           `json:"price_idr"`
	StrikethroughIdr *int64          `json:"strikethrough_price_idr,omitempty"`
	Limits           json.RawMessage `json:"limits"`
	SortOrder        int32           `json:"sort_order"`
}

type listPackagesOutput struct {
	Body struct {
		Packages []packageDTO `json:"packages"`
	}
}

type createOrderInput struct {
	Body struct {
		PackageCode  string `json:"package_code" pattern:"^[a-z0-9-]{1,32}$"`
		ReceiptEmail string `json:"receipt_email,omitempty" format:"email" maxLength:"254"`
	}
}

type createOrderOutput struct {
	Body struct {
		OrderID     uuid.UUID `json:"order_id"`
		PublicCode  string    `json:"public_code"`
		PackageCode string    `json:"package_code"`
		AmountIdr   int64     `json:"amount_idr"`
		Status      string    `json:"status"`
		PaymentURL  string    `json:"payment_url"`
		ExpiresAt   time.Time `json:"expires_at"`
	}
}

type listOrdersInput struct {
	Limit  int32 `query:"limit" minimum:"1" maximum:"100" default:"20"`
	Offset int32 `query:"offset" minimum:"0" default:"0"`
}

type orderDTO struct {
	ID          uuid.UUID  `json:"id"`
	PublicCode  string     `json:"public_code"`
	PackageCode string     `json:"package_code"`
	AmountIdr   int64      `json:"amount_idr"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type listOrdersOutput struct {
	Body struct {
		Orders []orderDTO `json:"orders"`
		Total  int64      `json:"total"`
	}
}

type getOrderInput struct {
	ID uuid.UUID `path:"id"`
}

type getOrderOutput struct {
	Body orderDTO
}

func toOrderDTO(o sqlc.Order) orderDTO {
	code := ""
	var snap struct {
		Code string `json:"code"`
	}
	if len(o.PackageSnapshot) > 0 {
		_ = json.Unmarshal(o.PackageSnapshot, &snap)
		code = snap.Code
	}
	return orderDTO{
		ID: o.ID, PublicCode: o.PublicCode, PackageCode: code,
		AmountIdr: o.AmountIdr, Status: o.Status,
		PaidAt: o.PaidAt, ExpiresAt: o.ExpiresAt, CreatedAt: o.CreatedAt,
	}
}

func requireAuth(ctx context.Context) (auth.Info, error) {
	info, ok := auth.InfoFrom(ctx)
	if !ok {
		return info, huma.Error401Unauthorized("belum login")
	}
	return info, nil
}

func (h *Handlers) listPackages(ctx context.Context, _ *struct{}) (*listPackagesOutput, error) {
	pkgs, err := h.Svc.ListPackages(ctx)
	if err != nil {
		return nil, err
	}
	out := &listPackagesOutput{}
	out.Body.Packages = make([]packageDTO, 0, len(pkgs))
	for _, p := range pkgs {
		out.Body.Packages = append(out.Body.Packages, packageDTO{
			ID: p.ID, Code: p.Code, Name: p.Name, PriceIdr: p.PriceIdr,
			StrikethroughIdr: p.StrikethroughPriceIdr,
			Limits:           json.RawMessage(p.Limits), SortOrder: p.SortOrder,
		})
	}
	return out, nil
}

func (h *Handlers) createOrder(ctx context.Context, in *createOrderInput) (*createOrderOutput, error) {
	info, err := requireAuth(ctx)
	if err != nil {
		return nil, err
	}
	// Data pembeli untuk POP diambil dari profil user (sesi terautentikasi).
	user, err := h.Svc.userProfile(ctx, info.UserID)
	if err != nil {
		return nil, err
	}
	res, err := h.Svc.CreateOrder(ctx, info.UserID, in.Body.PackageCode, CustomerInfo{
		DisplayName:  user.DisplayName,
		Email:        derefStr(user.Email),
		Phone:        derefStr(user.PhoneE164),
		ReceiptEmail: in.Body.ReceiptEmail,
	})
	if err != nil {
		if errors.Is(err, ErrNotConfigured) {
			return nil, huma.Error503ServiceUnavailable("pembayaran belum dikonfigurasi")
		}
		if errors.Is(err, ErrOrderNotFound) {
			return nil, huma.Error404NotFound("order tidak ditemukan")
		}
		// 400 untuk input bisnis (paket tidak ada / email struk); 502 untuk
		// kegagalan gateway. Pesan error layanan sudah aman (tanpa rahasia).
		if errors.Is(err, ErrPackageNotFound) {
			return nil, huma.Error400BadRequest("paket tidak ditemukan")
		}
		if errors.Is(err, ErrReceiptEmail) {
			return nil, huma.Error400BadRequest("email struk wajib diisi dan valid")
		}
		return nil, huma.Error502BadGateway("gagal membuat transaksi pembayaran")
	}
	out := &createOrderOutput{}
	out.Body.OrderID = res.Order.ID
	out.Body.PublicCode = res.Order.PublicCode
	out.Body.PackageCode = in.Body.PackageCode
	out.Body.AmountIdr = res.Order.AmountIdr
	out.Body.Status = res.Order.Status
	out.Body.PaymentURL = res.PaymentURL
	out.Body.ExpiresAt = res.ExpiresAt
	return out, nil
}

func (h *Handlers) listOrders(ctx context.Context, in *listOrdersInput) (*listOrdersOutput, error) {
	info, err := requireAuth(ctx)
	if err != nil {
		return nil, err
	}
	orders, total, err := h.Svc.ListOrders(ctx, info.UserID, in.Limit, in.Offset)
	if err != nil {
		return nil, err
	}
	out := &listOrdersOutput{}
	out.Body.Total = total
	out.Body.Orders = make([]orderDTO, 0, len(orders))
	for _, o := range orders {
		out.Body.Orders = append(out.Body.Orders, toOrderDTO(o))
	}
	return out, nil
}

func (h *Handlers) getOrder(ctx context.Context, in *getOrderInput) (*getOrderOutput, error) {
	info, err := requireAuth(ctx)
	if err != nil {
		return nil, err
	}
	o, err := h.Svc.GetOrder(ctx, info.UserID, in.ID)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			return nil, huma.Error404NotFound("order tidak ditemukan")
		}
		return nil, err
	}
	return &getOrderOutput{Body: toOrderDTO(o)}, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ---------- Callback Duitku (chi mentah) ----------

// CallbackHandler adalah http.Handler untuk POST /v1/payments/callback.
// Membalas "SUCCESS" (text/plain, HTTP 200) HANYA setelah pemrosesan
// ter-commit; kegagalan validasi -> 400; kegagalan sementara -> 502 agar
// Duitku mengulang (idempotensi membuat pengulangan aman).
type CallbackHandler struct {
	Svc    *Service
	Logger *slog.Logger
}

func (h *CallbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	// Batas body sudah ditegakkan middleware bodyLimit (64 KiB).
	if err := r.ParseForm(); err != nil {
		writeCallbackError(w, http.StatusBadRequest, "form tidak dapat di-parse")
		return
	}
	outcome, err := h.Svc.ProcessCallback(r.Context(), r.Form)
	if err != nil {
		if errors.Is(err, ErrNotConfigured) {
			writeCallbackError(w, http.StatusServiceUnavailable, "pembayaran belum dikonfigurasi")
			return
		}
		if errors.Is(err, ErrCallbackTransient) {
			writeCallbackError(w, http.StatusBadGateway, "gagal sementara, Duitku akan mengulang")
			return
		}
		writeCallbackError(w, http.StatusBadRequest, "callback ditolak")
		return
	}
	if h.Logger != nil {
		h.Logger.InfoContext(r.Context(), "callback duitku diproses",
			slog.String("outcome", string(outcome)),
			slog.String("merchantOrderId", r.Form.Get("merchantOrderId")),
			slog.String("resultCode", r.Form.Get("resultCode")))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("SUCCESS"))
}

func writeCallbackError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":%q}`, msg)
}
