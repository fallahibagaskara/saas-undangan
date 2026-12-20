package invitations

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// RegisterRoutes mendaftarkan endpoint invitations di huma API.
func RegisterRoutes(api huma.API, svc *Service) {
	h := &handlers{svc: svc}

	huma.Register(api, huma.Operation{
		OperationID: "createInvitation",
		Method:      "POST",
		Path:        "/v1/invitations",
		Summary:     "Buat undangan dari order yang sudah dibayar",
		Tags:        []string{"invitations"},
	}, h.create)
	huma.Register(api, huma.Operation{
		OperationID: "listInvitations",
		Method:      "GET",
		Path:        "/v1/invitations",
		Summary:     "Daftar undangan milik user",
		Tags:        []string{"invitations"},
	}, h.list)
	huma.Register(api, huma.Operation{
		OperationID: "getInvitation",
		Method:      "GET",
		Path:        "/v1/invitations/{id}",
		Summary:     "Detail undangan",
		Tags:        []string{"invitations"},
	}, h.get)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationMeta",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}",
		Summary:     "Ubah judul/slug undangan",
		Tags:        []string{"invitations"},
	}, h.updateMeta)
	huma.Register(api, huma.Operation{
		OperationID: "patchInvitationMeta",
		Method:      "PATCH",
		Path:        "/v1/invitations/{id}",
		Summary:     "Ubah sebagian judul/slug undangan (hanya field yang dikirim)",
		Tags:        []string{"invitations"},
	}, h.patchMeta)
	huma.Register(api, huma.Operation{
		OperationID: "getInvitationData",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/data",
		Summary:     "Ambil data undangan (nama, acara, rekening, ...)",
		Tags:        []string{"invitations"},
	}, h.getData)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationData",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/data",
		Summary:     "Simpan data undangan (validasi JSON Schema)",
		Tags:        []string{"invitations"},
	}, h.updateData)
	huma.Register(api, huma.Operation{
		OperationID: "getInvitationSections",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/sections",
		Summary:     "Daftar section undangan",
		Tags:        []string{"invitations"},
	}, h.getSections)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationSections",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/sections",
		Summary:     "Ganti seluruh section (validasi skema + kuota paket)",
		Tags:        []string{"invitations"},
	}, h.updateSections)
	huma.Register(api, huma.Operation{
		OperationID: "publishInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/publish",
		Summary:     "Publish: render snapshot + simpan + purge cache",
		Tags:        []string{"invitations"},
	}, h.publish)
	huma.Register(api, huma.Operation{
		OperationID: "suspendInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/suspend",
		Summary:     "Suspend undangan terpublish",
		Tags:        []string{"invitations"},
	}, h.suspend)
	huma.Register(api, huma.Operation{
		OperationID: "unpublishInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/unpublish",
		Summary:     "Kembalikan undangan terpublish ke draft",
		Tags:        []string{"invitations"},
	}, h.unpublish)
	huma.Register(api, huma.Operation{
		OperationID: "resumeInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/resume",
		Summary:     "Aktifkan kembali undangan yang di-suspend",
		Tags:        []string{"invitations"},
	}, h.resume)
	huma.Register(api, huma.Operation{
		OperationID: "previewInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/preview",
		Summary:     "Render pratinjau draft (tanpa menyimpan versi)",
		Tags:        []string{"invitations"},
	}, h.preview)
	huma.Register(api, huma.Operation{
		OperationID: "listInvitationVersions",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/versions",
		Summary:     "Riwayat versi publish",
		Tags:        []string{"invitations"},
	}, h.listVersions)
	huma.Register(api, huma.Operation{
		OperationID: "rollbackInvitation",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/versions/{version}/rollback",
		Summary:     "Pulihkan versi lama sebagai publish baru",
		Tags:        []string{"invitations"},
	}, h.rollback)
	huma.Register(api, huma.Operation{
		OperationID: "createGuest",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/guests",
		Summary:     "Tambah tamu + token undangan (token hanya ditampilkan sekali)",
		Tags:        []string{"invitations"},
	}, h.createGuest)
	huma.Register(api, huma.Operation{
		OperationID: "listGuests",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/guests",
		Summary:     "Daftar tamu undangan",
		Tags:        []string{"invitations"},
	}, h.listGuests)
	huma.Register(api, huma.Operation{
		OperationID: "listRSVPs",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/rsvps",
		Summary:     "Daftar RSVP undangan",
		Tags:        []string{"invitations"},
	}, h.listRSVPs)
	huma.Register(api, huma.Operation{
		OperationID: "listWishes",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/wishes",
		Summary:     "Daftar ucapan (termasuk antrean review)",
		Tags:        []string{"invitations"},
	}, h.listWishes)
	huma.Register(api, huma.Operation{
		OperationID: "moderateWish",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/wishes/{wishId}/moderate",
		Summary:     "Terbitkan/sembunyikan ucapan",
		Tags:        []string{"invitations"},
	}, h.moderateWish)
	huma.Register(api, huma.Operation{
		OperationID: "listThemes",
		Method:      "GET",
		Path:        "/v1/themes",
		Summary:     "Daftar tema aktif dari katalog DB (QA-EDT-02)",
		Tags:        []string{"invitations"},
	}, h.listThemes)
	huma.Register(api, huma.Operation{
		OperationID: "listInvitationMedia",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/media",
		Summary:     "Daftar aset media milik undangan (QA-EDT-03)",
		Tags:        []string{"invitations"},
	}, h.listMedia)
	huma.Register(api, huma.Operation{
		OperationID: "reissueGuestToken",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/guests/{guestId}/reissue",
		Summary:     "Ambil-ulang tautan tamu: token baru, token lama dicabut (QA-EDT-04)",
		Tags:        []string{"invitations"},
	}, h.reissueGuest)
	huma.Register(api, huma.Operation{
		OperationID: "generateGuestQR",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/guests/{guestId}/qr",
		Summary:     "Buat/ganti token QR check-in tamu (token mentah hanya sekali; butuh paket QR check-in)",
		Tags:        []string{"invitations"},
	}, h.generateQR)
	huma.Register(api, huma.Operation{
		OperationID: "getGuestQR",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/guests/{guestId}/qr",
		Summary:     "Status token QR tamu (tanpa token mentah)",
		Tags:        []string{"invitations"},
	}, h.getQR)
	huma.Register(api, huma.Operation{
		OperationID: "checkinGuest",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/checkin",
		Summary:     "Check-in tamu dari token QR pindaian (sesi owner; idempoten)",
		Tags:        []string{"invitations"},
	}, h.checkin)
	huma.Register(api, huma.Operation{
		OperationID: "listCheckins",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/checkins",
		Summary:     "Daftar kehadiran (tamu yang sudah check-in) + hitungan",
		Tags:        []string{"invitations"},
	}, h.listCheckins)
	huma.Register(api, huma.Operation{
		OperationID: "getUsherPINStatus",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/usher-pin",
		Summary:     "Status PIN usher undangan (tanpa PIN mentah)",
		Tags:        []string{"invitations"},
	}, h.getUsherPIN)
	huma.Register(api, huma.Operation{
		OperationID: "createUsherPIN",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/usher-pin",
		Summary:     "Buat/ganti PIN usher (PIN mentah hanya sekali; sesi usher lama gugur; butuh paket QR check-in)",
		Tags:        []string{"invitations"},
	}, h.createUsherPIN)
	huma.Register(api, huma.Operation{
		OperationID: "disableUsherPIN",
		Method:      "DELETE",
		Path:        "/v1/invitations/{id}/usher-pin",
		Summary:     "Nonaktifkan PIN usher + cabut semua sesi usher",
		Tags:        []string{"invitations"},
	}, h.disableUsherPIN)
	huma.Register(api, huma.Operation{
		OperationID: "usherLogin",
		Method:      "POST",
		Path:        "/v1/usher/login",
		Summary:     "Login usher dengan slug undangan + PIN acara (sesi terbatas 12 jam)",
		Tags:        []string{"usher"},
	}, h.usherLogin)
	huma.Register(api, huma.Operation{
		OperationID: "usherMe",
		Method:      "GET",
		Path:        "/v1/usher/me",
		Summary:     "Undangan terikat sesi usher (Bearer)",
		Tags:        []string{"usher"},
	}, h.usherMe)
	huma.Register(api, huma.Operation{
		OperationID: "usherCheckin",
		Method:      "POST",
		Path:        "/v1/usher/checkin",
		Summary:     "Check-in tamu lewat sesi usher (Bearer; undangan dari sesi; idempoten)",
		Tags:        []string{"usher"},
	}, h.usherCheckin)
	huma.Register(api, huma.Operation{
		OperationID: "usherCheckins",
		Method:      "GET",
		Path:        "/v1/usher/checkins",
		Summary:     "Daftar kehadiran + hitungan lewat sesi usher (Bearer)",
		Tags:        []string{"usher"},
	}, h.usherCheckins)
	huma.Register(api, huma.Operation{
		OperationID: "usherLogout",
		Method:      "POST",
		Path:        "/v1/usher/logout",
		Summary:     "Cabut sesi usher sendiri (Bearer; idempoten)",
		Tags:        []string{"usher"},
	}, h.usherLogout)
	huma.Register(api, huma.Operation{
		OperationID: "createGiftRegistryItem",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/gift-registry",
		Summary:     "Tambah barang ke Gift Registry undangan",
		Tags:        []string{"invitations"},
	}, h.createRegistryItem)
	huma.Register(api, huma.Operation{
		OperationID: "listGiftRegistryItems",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/gift-registry",
		Summary:     "Daftar Gift Registry undangan (termasuk nama pengklaim)",
		Tags:        []string{"invitations"},
	}, h.listRegistryItems)
	huma.Register(api, huma.Operation{
		OperationID: "updateGiftRegistryItem",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/gift-registry/{itemId}",
		Summary:     "Ubah barang Gift Registry (clear_claim melepas klaim tamu)",
		Tags:        []string{"invitations"},
	}, h.updateRegistryItem)
	huma.Register(api, huma.Operation{
		OperationID: "deleteGiftRegistryItem",
		Method:      "DELETE",
		Path:        "/v1/invitations/{id}/gift-registry/{itemId}",
		Summary:     "Hapus barang dari Gift Registry",
		Tags:        []string{"invitations"},
	}, h.deleteRegistryItem)
	huma.Register(api, huma.Operation{
		OperationID: "importGuests",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/guests/import",
		Summary:     "Impor tamu dari berkas CSV (validasi per baris + laporan duplikat/gagal)",
		Tags:        []string{"invitations"},
	}, h.importGuests)
	huma.Register(api, huma.Operation{
		OperationID: "createInvitationVariant",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/variants",
		Summary:     "Buat varian segmen (Split Invitation) — section diinisialisasi dari basis",
		Tags:        []string{"invitations"},
	}, h.createVariant)
	huma.Register(api, huma.Operation{
		OperationID: "listInvitationVariants",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/variants",
		Summary:     "Daftar varian segmen undangan",
		Tags:        []string{"invitations"},
	}, h.listVariants)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationVariant",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/variants/{variantId}",
		Summary:     "Ubah nama / penanda default varian",
		Tags:        []string{"invitations"},
	}, h.updateVariant)
	huma.Register(api, huma.Operation{
		OperationID: "deleteInvitationVariant",
		Method:      "DELETE",
		Path:        "/v1/invitations/{id}/variants/{variantId}",
		Summary:     "Hapus varian (tamu yang menunjuknya kembali ke basis)",
		Tags:        []string{"invitations"},
	}, h.deleteVariant)
	huma.Register(api, huma.Operation{
		OperationID: "getInvitationVariantSections",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/variants/{variantId}/sections",
		Summary:     "Daftar section milik varian",
		Tags:        []string{"invitations"},
	}, h.getVariantSections)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationVariantSections",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/variants/{variantId}/sections",
		Summary:     "Ganti seluruh section varian (validasi sama seperti section basis)",
		Tags:        []string{"invitations"},
	}, h.updateVariantSections)
	huma.Register(api, huma.Operation{
		OperationID: "previewInvitationVariant",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/variants/{variantId}/preview",
		Summary:     "Render pratinjau draft varian (tanpa menyimpan versi)",
		Tags:        []string{"invitations"},
	}, h.previewVariant)
	huma.Register(api, huma.Operation{
		OperationID: "getInvitationVariantData",
		Method:      "GET",
		Path:        "/v1/invitations/{id}/variants/{variantId}/data",
		Summary:     "Timpaan data teks inti milik varian ({} = memakai data basis)",
		Tags:        []string{"invitations"},
	}, h.getVariantData)
	huma.Register(api, huma.Operation{
		OperationID: "updateInvitationVariantData",
		Method:      "PUT",
		Path:        "/v1/invitations/{id}/variants/{variantId}/data",
		Summary:     "Ganti timpaan data teks inti varian (basis tidak pernah diubah)",
		Tags:        []string{"invitations"},
	}, h.updateVariantData)
	huma.Register(api, huma.Operation{
		OperationID: "assignGuestVariant",
		Method:      "POST",
		Path:        "/v1/invitations/{id}/guests/{guestId}/variant",
		Summary:     "Tetapkan tamu ke varian segmen (variant_id kosong = kembali ke basis)",
		Tags:        []string{"invitations"},
	}, h.assignGuestVariant)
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
	// "melebihi" SENGAJA bukan pemicu 403 (QA-BEBAS-03): penolakan
	// geometri block bebas ("x+lebar melebihi bidang") adalah 400.
	// Penolakan kuota paket tetap 403 lewat kata "kuota" pada pesannya
	// sendiri (mis. "video %d melebihi kuota paket" — terpicu "kuota",
	// bukan "melebihi").
	case strings.Contains(msg, "kuota"), strings.Contains(msg, "sudah dipakai"),
		strings.Contains(msg, "tidak mendukung"), strings.Contains(msg, "ditangguhkan"):
		return huma.Error403Forbidden(msg)
	case strings.Contains(msg, "belum lunas"), strings.Contains(msg, "tidak bisa"), strings.Contains(msg, "hanya undangan"):
		return huma.Error409Conflict(msg)
	default:
		return huma.Error400BadRequest(msg)
	}
}

// --- DTO ---

type invitationDTO struct {
	ID             string  `json:"id"`
	OwnerID        string  `json:"owner_id"`
	PackageID      string  `json:"package_id,omitempty"`
	OrderID        string  `json:"order_id,omitempty"`
	Slug           string  `json:"slug"`
	Title          string  `json:"title"`
	Status         string  `json:"status"`
	CurrentVersion int     `json:"current_version"`
	PublishedAt    *string `json:"published_at,omitempty"`
	ExpiresAt      *string `json:"expires_at,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

func toDTO(inv sqlc.Invitation) invitationDTO {
	d := invitationDTO{
		ID: inv.ID.String(), OwnerID: inv.OwnerID.String(),
		Slug: inv.Slug, Title: inv.Title, Status: inv.Status,
		CurrentVersion: int(inv.CurrentVersion),
		CreatedAt:      inv.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:      inv.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if inv.PackageID.Valid {
		d.PackageID = uuid.UUID(inv.PackageID.Bytes).String()
	}
	if inv.OrderID.Valid {
		d.OrderID = uuid.UUID(inv.OrderID.Bytes).String()
	}
	if inv.PublishedAt != nil {
		s := inv.PublishedAt.Format("2006-01-02T15:04:05Z07:00")
		d.PublishedAt = &s
	}
	if inv.ExpiresAt != nil {
		s := inv.ExpiresAt.Format("2006-01-02T15:04:05Z07:00")
		d.ExpiresAt = &s
	}
	return d
}

type sectionDTO struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Variant  string          `json:"variant"`
	Position int             `json:"position"`
	Enabled  bool            `json:"enabled"`
	Config   json.RawMessage `json:"config"`
}

func toSectionDTO(s sqlc.InvitationSection) sectionDTO {
	return sectionDTO{
		ID: s.ID.String(), Type: s.Type, Variant: s.Variant,
		Position: int(s.Position), Enabled: s.IsEnabled, Config: s.Config,
	}
}

// --- handlers ---

type createInput struct {
	OrderID string `json:"order_id" required:"true" format:"uuid"`
	Slug    string `json:"slug,omitempty"`
	Title   string `json:"title,omitempty"`
	// Mode susunan awal: "template" (bawaan — 9 section baku) atau
	// "kosong" ("Mulai dari Kosong" Fase B — cover minimal saja).
	// Kosong/absen = template. Hanya berarti saat undangan benar-benar
	// dibuat; order yang sudah punya undangan mengembalikan yang ada.
	Mode string `json:"mode,omitempty" enum:"template,kosong"`
}

type createOutput struct {
	Body invitationDTO `json:"body"`
}

func (h *handlers) create(ctx context.Context, in *struct {
	Body createInput
}) (*createOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	orderID, err := uuid.Parse(in.Body.OrderID)
	if err != nil {
		return nil, huma.Error400BadRequest("order_id tidak valid")
	}
	inv, err := h.svc.CreateFromOrderMode(ctx, userID, orderID, in.Body.Slug, in.Body.Title, in.Body.Mode)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &createOutput{Body: toDTO(inv)}, nil
}

type listInput struct {
	Limit  int `query:"limit" default:"20" maximum:"100"`
	Offset int `query:"offset" default:"0"`
}

type listOutput struct {
	Body struct {
		Items []invitationDTO `json:"items"`
		Total int64           `json:"total"`
	} `json:"body"`
}

func (h *handlers) list(ctx context.Context, in *listInput) (*listOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	items, total, err := h.svc.List(ctx, userID, in.Limit, in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &listOutput{}
	out.Body.Items = make([]invitationDTO, 0, len(items))
	for _, it := range items {
		out.Body.Items = append(out.Body.Items, toDTO(it))
	}
	out.Body.Total = total
	return out, nil
}

type idInput struct {
	ID string `path:"id" format:"uuid"`
}

type getOutput struct {
	Body invitationDTO `json:"body"`
}

func (h *handlers) get(ctx context.Context, in *idInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.Get(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

type updateMetaInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Title string `json:"title" required:"true"`
		Slug  string `json:"slug" required:"true"`
	} `json:"body"`
}

func (h *handlers) updateMeta(ctx context.Context, in *updateMetaInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.UpdateMeta(ctx, userID, id, in.Body.Title, in.Body.Slug)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

type patchMetaInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Title *string `json:"title,omitempty" minLength:"1"`
		Slug  *string `json:"slug,omitempty"`
	} `json:"body"`
}

func (h *handlers) patchMeta(ctx context.Context, in *patchMetaInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.PatchMeta(ctx, userID, id, in.Body.Title, in.Body.Slug)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

type dataOutput struct {
	Body json.RawMessage `json:"body"`
}

func (h *handlers) getData(ctx context.Context, in *idInput) (*dataOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	raw, err := h.svc.GetData(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &dataOutput{Body: raw}, nil
}

type updateDataInput struct {
	ID   string          `path:"id"`
	Body json.RawMessage `json:"body"`
}

func (h *handlers) updateData(ctx context.Context, in *updateDataInput) (*dataOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	raw, err := h.svc.UpdateData(ctx, userID, id, in.Body)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &dataOutput{Body: raw}, nil
}

type sectionsOutput struct {
	Body struct {
		Items []sectionDTO `json:"items"`
	} `json:"body"`
}

func (h *handlers) getSections(ctx context.Context, in *idInput) (*sectionsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.GetSections(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &sectionsOutput{}
	out.Body.Items = make([]sectionDTO, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toSectionDTO(r))
	}
	return out, nil
}

type updateSectionsInput struct {
	ID   string `path:"id"`
	Body struct {
		Sections []SectionInput `json:"sections" required:"true"`
	} `json:"body"`
}

func (h *handlers) updateSections(ctx context.Context, in *updateSectionsInput) (*sectionsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ReplaceSections(ctx, userID, id, in.Body.Sections)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &sectionsOutput{}
	out.Body.Items = make([]sectionDTO, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toSectionDTO(r))
	}
	return out, nil
}

type publishOutput struct {
	Body PublishResult `json:"body"`
}

func (h *handlers) publish(ctx context.Context, in *idInput) (*publishOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	res, err := h.svc.Publish(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &publishOutput{Body: *res}, nil
}

func (h *handlers) suspend(ctx context.Context, in *idInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.Suspend(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

func (h *handlers) unpublish(ctx context.Context, in *idInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.Unpublish(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

func (h *handlers) resume(ctx context.Context, in *idInput) (*getOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	inv, err := h.svc.Resume(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &getOutput{Body: toDTO(inv)}, nil
}

type previewOutput struct {
	Body struct {
		HTML     string `json:"html"`
		HTMLSize int    `json:"html_size"`
	} `json:"body"`
}

func (h *handlers) preview(ctx context.Context, in *idInput) (*previewOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	html, size, err := h.svc.Preview(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &previewOutput{}
	out.Body.HTML = html
	out.Body.HTMLSize = size
	return out, nil
}

type versionsOutput struct {
	Body struct {
		Items []struct {
			Version   int    `json:"version"`
			CreatedAt string `json:"created_at"`
		} `json:"items"`
	} `json:"body"`
}

func (h *handlers) listVersions(ctx context.Context, in *idInput) (*versionsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListVersions(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &versionsOutput{}
	out.Body.Items = make([]struct {
		Version   int    `json:"version"`
		CreatedAt string `json:"created_at"`
	}, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, struct {
			Version   int    `json:"version"`
			CreatedAt string `json:"created_at"`
		}{Version: int(r.Version), CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00")})
	}
	return out, nil
}

type rollbackInput struct {
	ID      string `path:"id" format:"uuid"`
	Version int    `path:"version"`
}

func (h *handlers) rollback(ctx context.Context, in *rollbackInput) (*publishOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	res, err := h.svc.Rollback(ctx, userID, id, in.Version)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &publishOutput{Body: *res}, nil
}

type createGuestInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Name  string `json:"name" required:"true" maxLength:"120"`
		Phone string `json:"phone,omitempty" maxLength:"30"`
		Group string `json:"group,omitempty" maxLength:"60"`
	} `json:"body"`
}

type createGuestOutput struct {
	Body struct {
		GuestID   string `json:"guest_id"`
		Name      string `json:"name"`
		Token     string `json:"token"`
		InviteURL string `json:"invite_url"`
	} `json:"body"`
}

func (h *handlers) createGuest(ctx context.Context, in *createGuestInput) (*createGuestOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	g, err := h.svc.CreateGuest(ctx, userID, id, in.Body.Name, in.Body.Phone, in.Body.Group)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &createGuestOutput{}
	out.Body.GuestID = g.Guest.ID.String()
	out.Body.Name = g.Guest.Name
	out.Body.Token = g.Token
	out.Body.InviteURL = g.InviteURL
	return out, nil
}

type guestItemDTO struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Phone     string  `json:"phone,omitempty"`
	Group     string  `json:"group,omitempty"`
	VariantID *string `json:"variant_id,omitempty"`
	CreatedAt string  `json:"created_at"`
}

type guestsOutput struct {
	Body struct {
		Items []guestItemDTO `json:"items"`
		Total int            `json:"total"`
	} `json:"body"`
}

func (h *handlers) listGuests(ctx context.Context, in *idInput) (*guestsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListGuests(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &guestsOutput{}
	out.Body.Items = make([]guestItemDTO, 0, len(rows))
	for _, g := range rows {
		item := guestItemDTO{ID: g.ID.String(), Name: g.Name, CreatedAt: g.CreatedAt.Format("2006-01-02T15:04:05Z07:00")}
		if g.PhoneE164 != nil {
			item.Phone = *g.PhoneE164
		}
		if g.GroupLabel != "" {
			item.Group = g.GroupLabel
		}
		if g.VariantID.Valid {
			s := uuid.UUID(g.VariantID.Bytes).String()
			item.VariantID = &s
		}
		out.Body.Items = append(out.Body.Items, item)
	}
	out.Body.Total = len(rows)
	return out, nil
}

type rsvpsOutput struct {
	Body struct {
		Items []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Attendance string `json:"attendance"`
			GuestCount int    `json:"guest_count"`
			CreatedAt  string `json:"created_at"`
		} `json:"items"`
		Total int `json:"total"`
	} `json:"body"`
}

func (h *handlers) listRSVPs(ctx context.Context, in *idInput) (*rsvpsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListRSVPs(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &rsvpsOutput{}
	out.Body.Items = make([]struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Attendance string `json:"attendance"`
		GuestCount int    `json:"guest_count"`
		CreatedAt  string `json:"created_at"`
	}, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Attendance string `json:"attendance"`
			GuestCount int    `json:"guest_count"`
			CreatedAt  string `json:"created_at"`
		}{ID: r.ID.String(), Name: r.Name, Attendance: r.Attendance, GuestCount: int(r.GuestCount), CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00")})
	}
	out.Body.Total = len(rows)
	return out, nil
}

type wishesOutput struct {
	Body struct {
		Items []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Message   string `json:"message"`
			IsHidden  bool   `json:"is_hidden"`
			HasLink   bool   `json:"has_link"`
			CreatedAt string `json:"created_at"`
		} `json:"items"`
		Total int `json:"total"`
	} `json:"body"`
}

func (h *handlers) listWishes(ctx context.Context, in *idInput) (*wishesOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListWishesOwner(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &wishesOutput{}
	out.Body.Items = make([]struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Message   string `json:"message"`
		IsHidden  bool   `json:"is_hidden"`
		HasLink   bool   `json:"has_link"`
		CreatedAt string `json:"created_at"`
	}, 0, len(rows))
	for _, w := range rows {
		out.Body.Items = append(out.Body.Items, struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Message   string `json:"message"`
			IsHidden  bool   `json:"is_hidden"`
			HasLink   bool   `json:"has_link"`
			CreatedAt string `json:"created_at"`
		}{ID: w.ID.String(), Name: w.Name, Message: w.Message, IsHidden: w.IsHidden, HasLink: w.HasLink, CreatedAt: w.CreatedAt.Format("2006-01-02T15:04:05Z07:00")})
	}
	out.Body.Total = len(rows)
	return out, nil
}

type moderateWishInput struct {
	ID     string `path:"id" format:"uuid"`
	WishID string `path:"wishId" format:"uuid"`
	Body   struct {
		Visible bool `json:"visible"`
	} `json:"body"`
}

type moderateWishOutput struct {
	Body struct {
		ID       string `json:"id"`
		IsHidden bool   `json:"is_hidden"`
	} `json:"body"`
}

// --- tema & media per undangan (QA-EDT-02/03) ---

type themeDTO struct {
	ID        string          `json:"id"`
	Slug      string          `json:"slug"`
	Name      string          `json:"name"`
	Category  string          `json:"category"`
	Tokens    json.RawMessage `json:"tokens"`
	IsPremium bool            `json:"is_premium"`
	SortOrder int             `json:"sort_order"`
}

type themesOutput struct {
	Body struct {
		Items []themeDTO `json:"items"`
	} `json:"body"`
}

func (h *handlers) listThemes(ctx context.Context, in *struct{}) (*themesOutput, error) {
	if _, err := actor(ctx); err != nil {
		return nil, err
	}
	rows, err := h.svc.ListThemes(ctx)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &themesOutput{}
	out.Body.Items = make([]themeDTO, 0, len(rows))
	for _, t := range rows {
		out.Body.Items = append(out.Body.Items, themeDTO{
			ID: t.ID.String(), Slug: t.Slug, Name: t.Name, Category: t.Category,
			Tokens: json.RawMessage(t.Tokens), IsPremium: t.IsPremium, SortOrder: int(t.SortOrder),
		})
	}
	return out, nil
}

type mediaAssetDTO struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Status      string `json:"status"`
	StorageKey  string `json:"storage_key"`
	CreatedAt   string `json:"created_at"`
}

type mediaListOutput struct {
	Body struct {
		Items []mediaAssetDTO `json:"items"`
		Total int             `json:"total"`
	} `json:"body"`
}

func (h *handlers) listMedia(ctx context.Context, in *struct {
	ID     string `path:"id" format:"uuid"`
	Limit  int    `query:"limit" default:"50" maximum:"100"`
	Offset int    `query:"offset" default:"0"`
}) (*mediaListOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, total, err := h.svc.ListMedia(ctx, userID, id, in.Limit, in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &mediaListOutput{}
	out.Body.Items = make([]mediaAssetDTO, 0, len(rows))
	for _, a := range rows {
		out.Body.Items = append(out.Body.Items, mediaAssetDTO{
			ID: a.ID.String(), Kind: a.Kind, ContentType: a.ContentType,
			SizeBytes: a.SizeBytes, Status: a.Status, StorageKey: a.StorageKey,
			CreatedAt: a.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	out.Body.Total = int(total)
	return out, nil
}

// --- ambil-ulang tautan tamu (QA-EDT-04) ---

type reissueGuestInput struct {
	ID      string `path:"id" format:"uuid"`
	GuestID string `path:"guestId" format:"uuid"`
}

func (h *handlers) reissueGuest(ctx context.Context, in *reissueGuestInput) (*createGuestOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	guestID, err := uuid.Parse(in.GuestID)
	if err != nil {
		return nil, huma.Error400BadRequest("guestId tidak valid")
	}
	g, err := h.svc.ReissueGuestToken(ctx, userID, id, guestID)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &createGuestOutput{}
	out.Body.GuestID = g.Guest.ID.String()
	out.Body.Name = g.Guest.Name
	out.Body.Token = g.Token
	out.Body.InviteURL = g.InviteURL
	return out, nil
}

func (h *handlers) moderateWish(ctx context.Context, in *moderateWishInput) (*moderateWishOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	wishID, err := uuid.Parse(in.WishID)
	if err != nil {
		return nil, huma.Error400BadRequest("wishId tidak valid")
	}
	w, err := h.svc.SetWishVisible(ctx, userID, id, wishID, in.Body.Visible)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &moderateWishOutput{}
	out.Body.ID = w.ID.String()
	out.Body.IsHidden = w.IsHidden
	return out, nil
}

// --- QR check-in (PRD-v2 §5.7) ---

type qrOutput struct {
	Body struct {
		GuestID string `json:"guest_id"`
		Token   string `json:"token,omitempty"`
		Payload string `json:"payload,omitempty"`
		Issued  bool   `json:"issued"`
	} `json:"body"`
}

func (h *handlers) generateQR(ctx context.Context, in *reissueGuestInput) (*qrOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	guestID, err := uuid.Parse(in.GuestID)
	if err != nil {
		return nil, huma.Error400BadRequest("guestId tidak valid")
	}
	tok, err := h.svc.GenerateQRToken(ctx, userID, id, guestID)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &qrOutput{}
	out.Body.GuestID = tok.GuestID
	out.Body.Token = tok.Token
	out.Body.Payload = tok.Payload
	out.Body.Issued = true
	return out, nil
}

func (h *handlers) getQR(ctx context.Context, in *reissueGuestInput) (*qrOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	guestID, err := uuid.Parse(in.GuestID)
	if err != nil {
		return nil, huma.Error400BadRequest("guestId tidak valid")
	}
	info, err := h.svc.GetQRInfo(ctx, userID, id, guestID)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &qrOutput{}
	out.Body.GuestID = info.GuestID
	out.Body.Issued = info.Issued
	return out, nil
}

type checkinInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		QRToken string `json:"qr_token" required:"true" minLength:"1" maxLength:"512"`
	} `json:"body"`
}

type checkinOutput struct {
	Body struct {
		GuestID          string `json:"guest_id"`
		Name             string `json:"name"`
		CheckedInAt      string `json:"checked_in_at"`
		AlreadyCheckedIn bool   `json:"already_checked_in"`
	} `json:"body"`
}

func (h *handlers) checkin(ctx context.Context, in *checkinInput) (*checkinOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	res, err := h.svc.CheckIn(ctx, userID, id, in.Body.QRToken)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &checkinOutput{}
	out.Body.GuestID = res.GuestID
	out.Body.Name = res.Name
	out.Body.CheckedInAt = res.CheckedInAt
	out.Body.AlreadyCheckedIn = res.AlreadyCheckedIn
	return out, nil
}

type checkinsOutput struct {
	Body struct {
		Items []struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			CheckedInAt *string `json:"checked_in_at,omitempty"`
		} `json:"items"`
		TotalGuests int64 `json:"total_guests"`
		CheckedIn   int64 `json:"checked_in"`
	} `json:"body"`
}

func (h *handlers) listCheckins(ctx context.Context, in *struct {
	ID     string `path:"id" format:"uuid"`
	Limit  int    `query:"limit" default:"200" maximum:"500"`
	Offset int    `query:"offset" default:"0"`
}) (*checkinsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	list, err := h.svc.ListCheckins(ctx, userID, id, in.Limit, in.Offset)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return toCheckinsOutput(list), nil
}

func toCheckinsOutput(list *CheckinList) *checkinsOutput {
	out := &checkinsOutput{}
	out.Body.Items = make([]struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		CheckedInAt *string `json:"checked_in_at,omitempty"`
	}, 0, len(list.Items))
	for _, g := range list.Items {
		item := struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			CheckedInAt *string `json:"checked_in_at,omitempty"`
		}{ID: g.ID.String(), Name: g.Name}
		if g.CheckedInAt != nil {
			ts := g.CheckedInAt.Format("2006-01-02T15:04:05Z07:00")
			item.CheckedInAt = &ts
		}
		out.Body.Items = append(out.Body.Items, item)
	}
	out.Body.TotalGuests = list.Total
	out.Body.CheckedIn = list.CheckedIn
	return out
}

func toCheckinOutput(res *CheckInResult) *checkinOutput {
	out := &checkinOutput{}
	out.Body.GuestID = res.GuestID
	out.Body.Name = res.Name
	out.Body.CheckedInAt = res.CheckedInAt
	out.Body.AlreadyCheckedIn = res.AlreadyCheckedIn
	return out
}

// --- PIN usher (gelombang 2, migrasi 00023) ---

type usherPINStatusOutput struct {
	Body UsherPINStatus `json:"body"`
}

type usherPINCreatedOutput struct {
	Body UsherPINCreated `json:"body"`
}

func (h *handlers) getUsherPIN(ctx context.Context, in *idInput) (*usherPINStatusOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	st, err := h.svc.GetUsherPINStatus(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &usherPINStatusOutput{Body: *st}, nil
}

func (h *handlers) createUsherPIN(ctx context.Context, in *idInput) (*usherPINCreatedOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	created, err := h.svc.CreateUsherPIN(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &usherPINCreatedOutput{Body: *created}, nil
}

func (h *handlers) disableUsherPIN(ctx context.Context, in *idInput) (*usherPINStatusOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	st, err := h.svc.DisableUsherPIN(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &usherPINStatusOutput{Body: *st}, nil
}

// usherBearer mengambil token sesi usher dari header Authorization.
// Sesi owner (cookie) SENGAJA tidak diterima di endpoint usher, dan
// sebaliknya token usher tidak membuka endpoint owner mana pun.
func usherBearer(header string) string {
	const prefix = "Bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return strings.TrimSpace(header[len(prefix):])
	}
	return ""
}

func (h *handlers) usherErr(err error) error {
	if errors.Is(err, ErrUsherLoginInvalid) || errors.Is(err, ErrUsherSessionInvalid) {
		return huma.Error401Unauthorized(err.Error())
	}
	return h.errStatus(err)
}

type usherLoginInput struct {
	Body struct {
		Slug string `json:"slug" required:"true" minLength:"1" maxLength:"64"`
		PIN  string `json:"pin" required:"true" minLength:"1" maxLength:"32"`
	} `json:"body"`
}

type usherLoginOutput struct {
	Body UsherLoginResult `json:"body"`
}

func (h *handlers) usherLogin(ctx context.Context, in *usherLoginInput) (*usherLoginOutput, error) {
	res, err := h.svc.UsherLogin(ctx, in.Body.Slug, in.Body.PIN)
	if err != nil {
		return nil, h.usherErr(err)
	}
	return &usherLoginOutput{Body: *res}, nil
}

type usherAuthInput struct {
	Authorization string `header:"Authorization"`
}

func (h *handlers) usherMe(ctx context.Context, in *usherAuthInput) (*usherLoginOutput, error) {
	res, err := h.svc.UsherMe(ctx, usherBearer(in.Authorization))
	if err != nil {
		return nil, h.usherErr(err)
	}
	return &usherLoginOutput{Body: *res}, nil
}

type usherCheckinInput struct {
	Authorization string `header:"Authorization"`
	Body          struct {
		QRToken string `json:"qr_token" required:"true" minLength:"1" maxLength:"512"`
	} `json:"body"`
}

func (h *handlers) usherCheckin(ctx context.Context, in *usherCheckinInput) (*checkinOutput, error) {
	res, err := h.svc.UsherCheckIn(ctx, usherBearer(in.Authorization), in.Body.QRToken)
	if err != nil {
		return nil, h.usherErr(err)
	}
	return toCheckinOutput(res), nil
}

func (h *handlers) usherCheckins(ctx context.Context, in *struct {
	Authorization string `header:"Authorization"`
	Limit         int    `query:"limit" default:"200" maximum:"500"`
	Offset        int    `query:"offset" default:"0"`
}) (*checkinsOutput, error) {
	list, err := h.svc.UsherListCheckins(ctx, usherBearer(in.Authorization), in.Limit, in.Offset)
	if err != nil {
		return nil, h.usherErr(err)
	}
	return toCheckinsOutput(list), nil
}

type usherLogoutOutput struct {
	Body struct {
		OK bool `json:"ok"`
	} `json:"body"`
}

func (h *handlers) usherLogout(ctx context.Context, in *usherAuthInput) (*usherLogoutOutput, error) {
	if err := h.svc.UsherLogout(ctx, usherBearer(in.Authorization)); err != nil {
		return nil, h.usherErr(err)
	}
	out := &usherLogoutOutput{}
	out.Body.OK = true
	return out, nil
}

// --- Split Invitation: varian segmen (migrasi 00017) ---

type variantDTO struct {
	ID         string `json:"id"`
	Key        string `json:"key"`
	Name       string `json:"name"`
	IsDefault  bool   `json:"is_default"`
	GuestCount int64  `json:"guest_count"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	// DataOverride adalah timpaan data teks inti varian (migrasi 00018);
	// {} berarti varian memakai data basis apa adanya.
	DataOverride json.RawMessage `json:"data_override"`
}

func toVariantDTO(v sqlc.InvitationVariant, guestCount int64) variantDTO {
	override := json.RawMessage(v.DataOverride)
	if len(override) == 0 {
		override = json.RawMessage("{}")
	}
	return variantDTO{
		ID: v.ID.String(), Key: v.Key, Name: v.Name, IsDefault: v.IsDefault,
		GuestCount:   guestCount,
		CreatedAt:    v.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    v.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		DataOverride: override,
	}
}

type variantOutput struct {
	Body variantDTO `json:"body"`
}

type variantsOutput struct {
	Body struct {
		Items []variantDTO `json:"items"`
		Total int          `json:"total"`
	} `json:"body"`
}

type variantIDInput struct {
	ID        string `path:"id" format:"uuid"`
	VariantID string `path:"variantId" format:"uuid"`
}

func parseVariantIDs(in *variantIDInput) (uuid.UUID, uuid.UUID, error) {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return uuid.Nil, uuid.Nil, huma.Error400BadRequest("id tidak valid")
	}
	vid, err := uuid.Parse(in.VariantID)
	if err != nil {
		return uuid.Nil, uuid.Nil, huma.Error400BadRequest("variantId tidak valid")
	}
	return id, vid, nil
}

type createVariantInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Key       string `json:"key" required:"true" maxLength:"30"`
		Name      string `json:"name" required:"true" maxLength:"80"`
		IsDefault bool   `json:"is_default,omitempty"`
	} `json:"body"`
}

func (h *handlers) createVariant(ctx context.Context, in *createVariantInput) (*variantOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	v, err := h.svc.CreateVariant(ctx, userID, id, in.Body.Key, in.Body.Name, in.Body.IsDefault)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &variantOutput{Body: toVariantDTO(v, 0)}, nil
}

func (h *handlers) listVariants(ctx context.Context, in *idInput) (*variantsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListVariants(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, v := range rows {
		ids = append(ids, v.ID)
	}
	counts, err := h.svc.VariantGuestCounts(ctx, userID, id, ids)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &variantsOutput{}
	out.Body.Items = make([]variantDTO, 0, len(rows))
	for _, v := range rows {
		out.Body.Items = append(out.Body.Items, toVariantDTO(v, counts[v.ID]))
	}
	out.Body.Total = len(rows)
	return out, nil
}

type updateVariantInput struct {
	ID        string `path:"id" format:"uuid"`
	VariantID string `path:"variantId" format:"uuid"`
	Body      struct {
		Name      string `json:"name" required:"true" maxLength:"80"`
		IsDefault bool   `json:"is_default"`
	} `json:"body"`
}

func (h *handlers) updateVariant(ctx context.Context, in *updateVariantInput) (*variantOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(&variantIDInput{ID: in.ID, VariantID: in.VariantID})
	if err != nil {
		return nil, err
	}
	v, err := h.svc.UpdateVariant(ctx, userID, id, vid, in.Body.Name, in.Body.IsDefault)
	if err != nil {
		return nil, h.errStatus(err)
	}
	counts, err := h.svc.VariantGuestCounts(ctx, userID, id, []uuid.UUID{vid})
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &variantOutput{Body: toVariantDTO(v, counts[vid])}, nil
}

type deleteVariantOutput struct {
	Body struct {
		Deleted bool `json:"deleted"`
	} `json:"body"`
}

func (h *handlers) deleteVariant(ctx context.Context, in *variantIDInput) (*deleteVariantOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(in)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteVariant(ctx, userID, id, vid); err != nil {
		return nil, h.errStatus(err)
	}
	out := &deleteVariantOutput{}
	out.Body.Deleted = true
	return out, nil
}

type variantSectionsOutput struct {
	Body struct {
		Items []sectionDTO `json:"items"`
	} `json:"body"`
}

func toVariantSectionDTO(s sqlc.InvitationVariantSection) sectionDTO {
	return sectionDTO{
		ID: s.ID.String(), Type: s.Type, Variant: s.Variant,
		Position: int(s.Position), Enabled: s.IsEnabled, Config: s.Config,
	}
}

func (h *handlers) getVariantSections(ctx context.Context, in *variantIDInput) (*variantSectionsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(in)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.GetVariantSections(ctx, userID, id, vid)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &variantSectionsOutput{}
	out.Body.Items = make([]sectionDTO, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toVariantSectionDTO(r))
	}
	return out, nil
}

type updateVariantSectionsInput struct {
	ID        string `path:"id" format:"uuid"`
	VariantID string `path:"variantId" format:"uuid"`
	Body      struct {
		Sections []SectionInput `json:"sections" required:"true"`
	} `json:"body"`
}

func (h *handlers) updateVariantSections(ctx context.Context, in *updateVariantSectionsInput) (*variantSectionsOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(&variantIDInput{ID: in.ID, VariantID: in.VariantID})
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.ReplaceVariantSections(ctx, userID, id, vid, in.Body.Sections)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &variantSectionsOutput{}
	out.Body.Items = make([]sectionDTO, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toVariantSectionDTO(r))
	}
	return out, nil
}

func (h *handlers) getVariantData(ctx context.Context, in *variantIDInput) (*dataOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(in)
	if err != nil {
		return nil, err
	}
	raw, err := h.svc.GetVariantData(ctx, userID, id, vid)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &dataOutput{Body: raw}, nil
}

type updateVariantDataInput struct {
	ID        string          `path:"id" format:"uuid"`
	VariantID string          `path:"variantId" format:"uuid"`
	Body      json.RawMessage `json:"body"`
}

func (h *handlers) updateVariantData(ctx context.Context, in *updateVariantDataInput) (*dataOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(&variantIDInput{ID: in.ID, VariantID: in.VariantID})
	if err != nil {
		return nil, err
	}
	raw, err := h.svc.UpdateVariantData(ctx, userID, id, vid, in.Body)
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &dataOutput{Body: raw}, nil
}

func (h *handlers) previewVariant(ctx context.Context, in *variantIDInput) (*previewOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, vid, err := parseVariantIDs(in)
	if err != nil {
		return nil, err
	}
	html, size, err := h.svc.PreviewVariant(ctx, userID, id, vid)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &previewOutput{}
	out.Body.HTML = html
	out.Body.HTMLSize = size
	return out, nil
}

type assignGuestVariantInput struct {
	ID      string `path:"id" format:"uuid"`
	GuestID string `path:"guestId" format:"uuid"`
	Body    struct {
		// VariantID kosong/null = tamu kembali ke basis.
		VariantID *string `json:"variant_id,omitempty" format:"uuid"`
	} `json:"body"`
}

type assignGuestVariantOutput struct {
	Body struct {
		GuestID   string  `json:"guest_id"`
		VariantID *string `json:"variant_id,omitempty"`
	} `json:"body"`
}

func (h *handlers) assignGuestVariant(ctx context.Context, in *assignGuestVariantInput) (*assignGuestVariantOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	guestID, err := uuid.Parse(in.GuestID)
	if err != nil {
		return nil, huma.Error400BadRequest("guestId tidak valid")
	}
	var variantID *uuid.UUID
	if in.Body.VariantID != nil && *in.Body.VariantID != "" {
		v, err := uuid.Parse(*in.Body.VariantID)
		if err != nil {
			return nil, huma.Error400BadRequest("variant_id tidak valid")
		}
		variantID = &v
	}
	g, err := h.svc.AssignGuestVariant(ctx, userID, id, guestID, variantID)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &assignGuestVariantOutput{}
	out.Body.GuestID = g.ID.String()
	if g.VariantID.Valid {
		s := uuid.UUID(g.VariantID.Bytes).String()
		out.Body.VariantID = &s
	}
	return out, nil
}
