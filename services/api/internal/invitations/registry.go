package invitations

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// ---------- Gift Registry (owner) ----------

// RegistryItemInput adalah isi form Gift Registry dari dashboard.
type RegistryItemInput struct {
	Name           string `json:"name"`
	EstimatedPrice *int64 `json:"estimated_price"` // rupiah; null = tidak ditampilkan
	StoreURL       string `json:"store_url"`
	Note           string `json:"note"`
	ClearClaim     bool   `json:"clear_claim,omitempty"` // hanya PUT: lepas klaim tamu
}

func validateRegistryInput(in RegistryItemInput) (RegistryItemInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		return in, fmt.Errorf("nama barang 1-120 karakter")
	}
	if in.EstimatedPrice != nil && (*in.EstimatedPrice < 0 || *in.EstimatedPrice > 1_000_000_000_000) {
		return in, fmt.Errorf("harga perkiraan tidak wajar")
	}
	in.StoreURL = strings.TrimSpace(in.StoreURL)
	if in.StoreURL != "" {
		if len(in.StoreURL) > 500 {
			return in, fmt.Errorf("tautan toko maksimal 500 karakter")
		}
		// Aturan Rizky: URL keluar wajib https (mencegah skema berbahaya).
		u, err := url.Parse(in.StoreURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return in, fmt.Errorf("tautan toko harus URL https:// yang valid")
		}
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 500 {
		return in, fmt.Errorf("catatan maksimal 500 karakter")
	}
	return in, nil
}

// CreateRegistryItem menambah satu barang ke Gift Registry undangan.
func (s *Service) CreateRegistryItem(ctx context.Context, userID, invitationID uuid.UUID, in RegistryItemInput) (sqlc.GiftRegistryItem, error) {
	in, err := validateRegistryInput(in)
	if err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	var item sqlc.GiftRegistryItem
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		maxPos, err := q.MaxGiftRegistryPosition(ctx, invitationID)
		if err != nil {
			return err
		}
		item, err = q.CreateGiftRegistryItem(ctx, sqlc.CreateGiftRegistryItemParams{
			InvitationID:   invitationID,
			Name:           in.Name,
			EstimatedPrice: in.EstimatedPrice,
			StoreUrl:       in.StoreURL,
			Note:           in.Note,
			Position:       maxPos + 1,
		})
		return err
	})
	if err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	s.audit(ctx, &userID, "gift_registry.created", "gift_registry_item", item.ID.String(), map[string]any{"invitation_id": invitationID.String()})
	return item, nil
}

// ListRegistryItems mengambil seluruh Gift Registry undangan (untuk owner,
// termasuk nama tamu pengklaim).
func (s *Service) ListRegistryItems(ctx context.Context, userID, invitationID uuid.UUID) ([]sqlc.GiftRegistryItem, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.GiftRegistryItem
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListGiftRegistryItems(ctx, invitationID)
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []sqlc.GiftRegistryItem{}
	}
	return rows, nil
}

// UpdateRegistryItem mengganti isi satu barang (full-replace seperti PUT
// lain di layanan ini). ClearClaim=true melepas klaim tamu yang ada.
func (s *Service) UpdateRegistryItem(ctx context.Context, userID, invitationID, itemID uuid.UUID, in RegistryItemInput) (sqlc.GiftRegistryItem, error) {
	in, err := validateRegistryInput(in)
	if err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	var item sqlc.GiftRegistryItem
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		existing, err := q.GetGiftRegistryItem(ctx, itemID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("barang tidak ditemukan")
			}
			return err
		}
		if existing.InvitationID != invitationID {
			return fmt.Errorf("barang tidak ditemukan")
		}
		if in.ClearClaim && existing.ClaimedAt != nil {
			if _, err := q.ClearGiftRegistryClaim(ctx, sqlc.ClearGiftRegistryClaimParams{
				ID: itemID, InvitationID: invitationID,
			}); err != nil {
				return err
			}
		}
		item, err = q.UpdateGiftRegistryItem(ctx, sqlc.UpdateGiftRegistryItemParams{
			ID:             itemID,
			Name:           in.Name,
			EstimatedPrice: in.EstimatedPrice,
			StoreUrl:       in.StoreURL,
			Note:           in.Note,
			InvitationID:   invitationID,
		})
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("barang tidak ditemukan")
			}
			return err
		}
		if in.ClearClaim {
			item.ClaimName = nil
			item.ClaimedAt = nil
		}
		return nil
	})
	if err != nil {
		return sqlc.GiftRegistryItem{}, err
	}
	s.audit(ctx, &userID, "gift_registry.updated", "gift_registry_item", itemID.String(), map[string]any{"invitation_id": invitationID.String()})
	return item, nil
}

// DeleteRegistryItem menghapus satu barang dari registry.
func (s *Service) DeleteRegistryItem(ctx context.Context, userID, invitationID, itemID uuid.UUID) error {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return err
	}
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.DeleteGiftRegistryItem(ctx, sqlc.DeleteGiftRegistryItemParams{
			ID: itemID, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("barang tidak ditemukan")
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.audit(ctx, &userID, "gift_registry.deleted", "gift_registry_item", itemID.String(), map[string]any{"invitation_id": invitationID.String()})
	return nil
}

// ---------- Gift Registry (publik) ----------

// PublicRegistryItem adalah tampilan publik satu barang: TANPA nama
// pengklaim (data pribadi tamu tidak pernah bocor ke publik).
type PublicRegistryItem struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	EstimatedPrice *int64 `json:"estimated_price,omitempty"`
	StoreURL       string `json:"store_url,omitempty"`
	Note           string `json:"note,omitempty"`
	Claimed        bool   `json:"claimed"`
}

// ListRegistryPublic mengambil registry untuk halaman publik undangan.
func (s *Service) ListRegistryPublic(ctx context.Context, inv sqlc.Invitation) ([]PublicRegistryItem, error) {
	if s.SystemPool == nil {
		return nil, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	q := sqlc.New(s.SystemPool)
	rows, err := q.ListGiftRegistryItems(ctx, inv.ID)
	if err != nil {
		return nil, err
	}
	items := make([]PublicRegistryItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, PublicRegistryItem{
			ID:             r.ID.String(),
			Name:           r.Name,
			EstimatedPrice: r.EstimatedPrice,
			StoreURL:       r.StoreUrl,
			Note:           r.Note,
			Claimed:        r.ClaimedAt != nil,
		})
	}
	return items, nil
}

// ClaimRegistryPublic menandai satu barang "akan dibeli" oleh tamu.
// Klaim atomik di level query (claimed_at IS NULL): balapan dua tamu ->
// tepat satu berhasil, yang lain menerima "sudah diklaim". Nama pengklaim
// hanya disimpan untuk owner; respons publik tidak memuatnya.
func (s *Service) ClaimRegistryPublic(ctx context.Context, inv sqlc.Invitation, itemID uuid.UUID, claimerName string) error {
	if s.SystemPool == nil {
		return fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	if inv.Status != "published" {
		return fmt.Errorf("undangan tidak tersedia")
	}
	if inv.ExpiresAt != nil && inv.ExpiresAt.Before(time.Now()) {
		return fmt.Errorf("undangan tidak tersedia")
	}
	name := strings.TrimSpace(claimerName)
	if name == "" || len(name) > 120 {
		return fmt.Errorf("nama 1-120 karakter")
	}
	q := sqlc.New(s.SystemPool)
	n, err := q.ClaimGiftRegistryItem(ctx, sqlc.ClaimGiftRegistryItemParams{
		ID: itemID, ClaimName: &name, InvitationID: inv.ID,
	})
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	// Tidak ada baris ter-update: barang tidak ada, atau sudah diklaim.
	if _, err := q.GetGiftRegistryItem(ctx, itemID); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("barang tidak ditemukan")
		}
		return err
	}
	return fmt.Errorf("barang sudah diklaim tamu lain")
}

// ---------- Handler Gift Registry (owner) ----------

// registryItemDTO adalah tampilan owner satu barang — termasuk nama tamu
// pengklaim (data ini TIDAK pernah keluar di endpoint publik).
type registryItemDTO struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	EstimatedPrice *int64  `json:"estimated_price,omitempty"`
	StoreURL       string  `json:"store_url,omitempty"`
	Note           string  `json:"note,omitempty"`
	Claimed        bool    `json:"claimed"`
	ClaimName      string  `json:"claim_name,omitempty"`
	ClaimedAt      *string `json:"claimed_at,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

func toRegistryItemDTO(r sqlc.GiftRegistryItem) registryItemDTO {
	dto := registryItemDTO{
		ID:             r.ID.String(),
		Name:           r.Name,
		EstimatedPrice: r.EstimatedPrice,
		StoreURL:       r.StoreUrl,
		Note:           r.Note,
		Claimed:        r.ClaimedAt != nil,
		CreatedAt:      r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:      r.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if r.ClaimName != nil {
		dto.ClaimName = *r.ClaimName
	}
	if r.ClaimedAt != nil {
		s := r.ClaimedAt.Format("2006-01-02T15:04:05Z07:00")
		dto.ClaimedAt = &s
	}
	return dto
}

type registryItemBody struct {
	Name           string `json:"name" required:"true" maxLength:"120"`
	EstimatedPrice *int64 `json:"estimated_price,omitempty"`
	StoreURL       string `json:"store_url,omitempty" maxLength:"500"`
	Note           string `json:"note,omitempty" maxLength:"500"`
	ClearClaim     bool   `json:"clear_claim,omitempty"`
}

type registryItemInput struct {
	ID   string           `path:"id" format:"uuid"`
	Body registryItemBody `json:"body"`
}

type registryItemUpdateInput struct {
	ID     string           `path:"id" format:"uuid"`
	ItemID string           `path:"itemId" format:"uuid"`
	Body   registryItemBody `json:"body"`
}

type registryItemPathInput struct {
	ID     string `path:"id" format:"uuid"`
	ItemID string `path:"itemId" format:"uuid"`
}

type registryItemOutput struct {
	Body registryItemDTO `json:"body"`
}

type registryListOutput struct {
	Body struct {
		Items []registryItemDTO `json:"items"`
		Total int               `json:"total"`
	} `json:"body"`
}

type registryOKOutput struct {
	Body struct {
		OK bool `json:"ok"`
	} `json:"body"`
}

func (h *handlers) createRegistryItem(ctx context.Context, in *registryItemInput) (*registryItemOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	item, err := h.svc.CreateRegistryItem(ctx, userID, id, RegistryItemInput{
		Name: in.Body.Name, EstimatedPrice: in.Body.EstimatedPrice,
		StoreURL: in.Body.StoreURL, Note: in.Body.Note,
	})
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &registryItemOutput{Body: toRegistryItemDTO(item)}, nil
}

func (h *handlers) listRegistryItems(ctx context.Context, in *idInput) (*registryListOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	rows, err := h.svc.ListRegistryItems(ctx, userID, id)
	if err != nil {
		return nil, h.errStatus(err)
	}
	out := &registryListOutput{}
	out.Body.Items = make([]registryItemDTO, 0, len(rows))
	for _, r := range rows {
		out.Body.Items = append(out.Body.Items, toRegistryItemDTO(r))
	}
	out.Body.Total = len(rows)
	return out, nil
}

func (h *handlers) updateRegistryItem(ctx context.Context, in *registryItemUpdateInput) (*registryItemOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	itemID, err := uuid.Parse(in.ItemID)
	if err != nil {
		return nil, huma.Error400BadRequest("itemId tidak valid")
	}
	item, err := h.svc.UpdateRegistryItem(ctx, userID, id, itemID, RegistryItemInput{
		Name: in.Body.Name, EstimatedPrice: in.Body.EstimatedPrice,
		StoreURL: in.Body.StoreURL, Note: in.Body.Note, ClearClaim: in.Body.ClearClaim,
	})
	if err != nil {
		return nil, h.errStatus(err)
	}
	return &registryItemOutput{Body: toRegistryItemDTO(item)}, nil
}

func (h *handlers) deleteRegistryItem(ctx context.Context, in *registryItemPathInput) (*registryOKOutput, error) {
	userID, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, huma.Error400BadRequest("id tidak valid")
	}
	itemID, err := uuid.Parse(in.ItemID)
	if err != nil {
		return nil, huma.Error400BadRequest("itemId tidak valid")
	}
	if err := h.svc.DeleteRegistryItem(ctx, userID, id, itemID); err != nil {
		return nil, h.errStatus(err)
	}
	out := &registryOKOutput{}
	out.Body.OK = true
	return out, nil
}
