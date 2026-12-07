package blast

// Handler HTTP WA Blast (PRD-v2 §5.8). Pola mengikuti
// internal/invitations/handlers.go (actor dari sesi, errStatus memetakan
// pesan error service ke status HTTP).

import (
	"context"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

// RegisterRoutes mendaftarkan endpoint blast ke API huma.
func RegisterRoutes(api huma.API, svc *Service) {
	h := &handlers{svc: svc}

	huma.Register(api, huma.Operation{
		OperationID: "createBlast",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/blast",
		Summary:     "Buat WA Blast ke daftar tamu (kuota paket ditegakkan; STOP dihormati)",
		Tags:        []string{"blast"},
	}, h.create)
	huma.Register(api, huma.Operation{
		OperationID: "listBlasts",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/blasts",
		Summary:     "Daftar WA Blast satu undangan",
		Tags:        []string{"blast"},
	}, h.list)
	huma.Register(api, huma.Operation{
		OperationID: "getBlast",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/blasts/{blastId}",
		Summary:     "Detail WA Blast + status per penerima",
		Tags:        []string{"blast"},
	}, h.get)
	huma.Register(api, huma.Operation{
		OperationID: "optOutWA",
		Method:      "POST",
		Path:        "/v1/wa/opt-out",
		Summary:     "Catat nomor sebagai opt-out STOP (tidak menerima blast berikutnya)",
		Tags:        []string{"blast"},
	}, h.optOut)
}

type handlers struct {
	svc *Service
}

func actor(ctx context.Context) (uuid.UUID, error) {
	info, ok := auth.InfoFrom(ctx)
	if !ok {
		return uuid.Nil, huma.Error401Unauthorized("sesi tidak ditemukan")
	}
	return info.UserID, nil
}

func (h *handlers) errStatus(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "tidak ditemukan"), strings.Contains(msg, "tidak tersedia"):
		return huma.Error404NotFound(msg)
	case strings.Contains(msg, "kuota"), strings.Contains(msg, "ditangguhkan"),
		strings.Contains(msg, "tidak mendukung"):
		return huma.Error403Forbidden(msg)
	case strings.Contains(msg, "tidak bisa"), strings.Contains(msg, "tidak dikonfigurasi"):
		return huma.Error409Conflict(msg)
	default:
		return huma.Error400BadRequest(msg)
	}
}

// --- DTO ---

type recipientDTO struct {
	ID            string  `json:"id"`
	GuestID       *string `json:"guest_id,omitempty"`
	Phone         string  `json:"phone_e164"`
	Status        string  `json:"status"`
	ProviderMsgID *string `json:"provider_message_id,omitempty"`
	Error         *string `json:"error,omitempty"`
	Attempts      int     `json:"attempts"`
	SentAt        *string `json:"sent_at,omitempty"`
	CreatedAt     string  `json:"created_at"`
}

func toRecipientDTO(r sqlc.WaBlastRecipient) recipientDTO {
	d := recipientDTO{
		ID: r.ID.String(), Phone: r.PhoneE164, Status: r.Status,
		Attempts: int(r.Attempts), CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if r.GuestID.Valid {
		s := uuid.UUID(r.GuestID.Bytes).String()
		d.GuestID = &s
	}
	if r.ProviderMsgID != nil {
		d.ProviderMsgID = r.ProviderMsgID
	}
	if r.Error != nil {
		d.Error = r.Error
	}
	if r.SentAt != nil {
		s := r.SentAt.Format("2006-01-02T15:04:05Z07:00")
		d.SentAt = &s
	}
	return d
}

type blastDTO struct {
	ID            string `json:"id"`
	InvitationID  string `json:"invitation_id"`
	TemplateName  string `json:"template_name"`
	Category      string `json:"category"`
	Language      string `json:"language"`
	Status        string `json:"status"`
	QuotaReserved int    `json:"quota_reserved"`
	Total         int    `json:"total"`
	SentCount     int    `json:"sent_count"`
	FailedCount   int    `json:"failed_count"`
	SkippedCount  int    `json:"skipped_count"`
	CreatedAt     string `json:"created_at"`
	CompletedAt   string `json:"completed_at,omitempty"`
}

func toBlastDTO(b sqlc.WaBlast) blastDTO {
	d := blastDTO{
		ID: b.ID.String(), InvitationID: b.InvitationID.String(),
		TemplateName: b.TemplateName, Category: b.Category, Language: b.Language,
		Status: b.Status, QuotaReserved: int(b.QuotaReserved), Total: int(b.Total),
		SentCount: int(b.SentCount), FailedCount: int(b.FailedCount),
		SkippedCount: int(b.SkippedCount),
		CreatedAt:    b.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if b.CompletedAt != nil {
		d.CompletedAt = b.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	return d
}

// --- handlers ---

type createBlastInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Category string   `json:"category" required:"true" enum:"invitation,rsvp_reminder,event_reminder,qr_code"`
		Language string   `json:"language,omitempty" default:"id" enum:"id,en"`
		GuestIDs []string `json:"guest_ids,omitempty"`
	} `json:"body"`
}

type createBlastOutput struct {
	Body struct {
		Blast      blastDTO       `json:"blast"`
		Recipients []recipientDTO `json:"recipients"`
	} `json:"body"`
}

func (h *handlers) create(ctx context.Context, in *createBlastInput) (*createBlastOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	var guestIDs []uuid.UUID
	for _, g := range in.Body.GuestIDs {
		gid, err := uuid.Parse(g)
		if err != nil {
			return nil, huma.Error400BadRequest("guest_ids tidak valid")
		}
		guestIDs = append(guestIDs, gid)
	}
	lang := in.Body.Language
	if lang == "" {
		lang = "id"
	}
	d, err := h.svc.CreateBlast(ctx, userID, id, wa.Category(in.Body.Category), lang, guestIDs)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &createBlastOutput{}
	out.Body.Blast = toBlastDTO(d.Blast)
	out.Body.Recipients = make([]recipientDTO, 0, len(d.Recipients))
	for _, r := range d.Recipients {
		out.Body.Recipients = append(out.Body.Recipients, toRecipientDTO(r))
	}
	return out, nil
}

type listBlastsOutput struct {
	Body struct {
		Items []blastDTO `json:"items"`
		Total int        `json:"total"`
	} `json:"body"`
}

func (h *handlers) list(ctx context.Context, in *struct {
	ID     string `path:"id" format:"uuid"`
	Limit  int    `query:"limit" default:"50" maximum:"100"`
	Offset int    `query:"offset" default:"0"`
}) (*listBlastsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, total, err := h.svc.ListBlasts(ctx, userID, id, in.Limit, in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &listBlastsOutput{}
	out.Body.Items = make([]blastDTO, 0, len(rows))
	for _, b := range rows {
		out.Body.Items = append(out.Body.Items, toBlastDTO(b))
	}
	out.Body.Total = int(total)
	return out, nil
}

type getBlastOutput struct {
	Body struct {
		Blast      blastDTO       `json:"blast"`
		Recipients []recipientDTO `json:"recipients"`
	} `json:"body"`
}

func (h *handlers) get(ctx context.Context, in *struct {
	ID      string `path:"id" format:"uuid"`
	BlastID string `path:"blastId" format:"uuid"`
}) (*getBlastOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	blastID, err := uuid.Parse(in.BlastID)
	if err != nil {
		return nil, huma.Error400BadRequest("blastId tidak valid")
	}
	d, err := h.svc.GetBlast(ctx, userID, id, blastID)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &getBlastOutput{}
	out.Body.Blast = toBlastDTO(d.Blast)
	out.Body.Recipients = make([]recipientDTO, 0, len(d.Recipients))
	for _, r := range d.Recipients {
		out.Body.Recipients = append(out.Body.Recipients, toRecipientDTO(r))
	}
	return out, nil
}

type optOutInput struct {
	Body struct {
		Phone  string `json:"phone" required:"true" minLength:"8" maxLength:"20"`
		Reason string `json:"reason,omitempty" maxLength:"120"`
	} `json:"body"`
}

type optOutOutput struct {
	Body struct {
		Phone    string `json:"phone"`
		OptedOut bool   `json:"opted_out"`
	} `json:"body"`
}

func (h *handlers) optOut(ctx context.Context, in *optOutInput) (*optOutOutput, error) {
	if _, err := actor(ctx); err != nil {
		return nil, err
	}
	if err := h.svc.OptOut(ctx, in.Body.Phone, in.Body.Reason); err != nil {
		return nil, h.errStatus(err)
	}
	out := &optOutOutput{}
	out.Body.Phone = in.Body.Phone
	out.Body.OptedOut = true
	return out, nil
}
