package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// ---------- Tamu (owner) ----------

// GuestWithToken adalah tamu baru beserta URL undangannya. Token mentah
// HANYA dikembalikan sekali di sini — tidak pernah disimpan, hanya hash
// SHA-256-nya. Owner yang kehilangan token harus membuat undangan baru.
type GuestWithToken struct {
	Guest     sqlc.Guest `json:"guest"`
	Token     string     `json:"token"`
	InviteURL string     `json:"invite_url"`
}

// CreateGuest membuat tamu + token undangan ≥128-bit (16 byte crypto/rand).
func (s *Service) CreateGuest(ctx context.Context, userID, invitationID uuid.UUID, name, phone, group string) (*GuestWithToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, fmt.Errorf("nama tamu 1-120 karakter")
	}
	if len(phone) > 30 {
		return nil, fmt.Errorf("telepon maksimal 30 karakter")
	}
	if len(group) > 60 {
		return nil, fmt.Errorf("grup maksimal 60 karakter")
	}
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, fmt.Errorf("gagal membuat token: %w", err)
	}
	raw := hex.EncodeToString(token[:])
	sum := sha256.Sum256([]byte(raw))
	var guest sqlc.Guest
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		var phonePtr *string
		if phone != "" {
			phonePtr = &phone
		}
		tokenHash := hex.EncodeToString(sum[:])
		g, err := q.CreateGuest(ctx, sqlc.CreateGuestParams{
			InvitationID:   invitationID,
			Name:           name,
			NormalizedName: validate.NormalizeName(name),
			PhoneE164:      phonePtr,
			GroupLabel:     group,
			TokenHash:      &tokenHash,
		})
		if err != nil {
			return err
		}
		guest = g
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &GuestWithToken{
		Guest:     guest,
		Token:     raw,
		InviteURL: s.invitationURL(inv.Slug) + "?t=" + raw,
	}, nil
}

// ReissueGuestToken mengeluarkan token undangan baru untuk tamu yang sama
// (QA-EDT-04): token lama langsung tidak berlaku karena hash-nya tertimpa
// (UPDATE token_hash, bukan INSERT tamu baru — tamu tidak tercatat ganda
// dan hitungan RSVP tidak rusak). Token mentah HANYA dikembalikan sekali
// di sini, seperti CreateGuest.
func (s *Service) ReissueGuestToken(ctx context.Context, userID, invitationID, guestID uuid.UUID) (*GuestWithToken, error) {
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, fmt.Errorf("gagal membuat token: %w", err)
	}
	raw := hex.EncodeToString(token[:])
	sum := sha256.Sum256([]byte(raw))
	tokenHash := hex.EncodeToString(sum[:])
	var guest sqlc.Guest
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		g, err := q.GetGuestByID(ctx, guestID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("tamu tidak ditemukan")
			}
			return err
		}
		if g.InvitationID != invitationID {
			return fmt.Errorf("tamu tidak ditemukan")
		}
		n, err := q.UpdateGuestTokenHash(ctx, sqlc.UpdateGuestTokenHashParams{
			ID: guestID, TokenHash: &tokenHash, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("tamu tidak ditemukan")
		}
		// Rotasi tautan mematikan SEMUA tautan personal tamu yang beredar:
		// token tautan WA Blast tamu ini ikut dicabut (migrasi 00016).
		// Tanpa ini, tautan blast lama tetap membuka undangan atas nama
		// tamu walau owner sudah mengganti tautan resminya.
		if _, err := q.RevokeGuestLinkTokens(ctx, guestID); err != nil {
			return fmt.Errorf("cabut token tautan lama: %w", err)
		}
		g.TokenHash = &tokenHash
		guest = g
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "guest.token_reissued", "guest", guestID.String(), map[string]any{"invitation_id": invitationID.String()})
	return &GuestWithToken{
		Guest:     guest,
		Token:     raw,
		InviteURL: s.invitationURL(inv.Slug) + "?t=" + raw,
	}, nil
}

// ListGuests mengambil daftar tamu undangan.
func (s *Service) ListGuests(ctx context.Context, userID, invitationID uuid.UUID) ([]sqlc.Guest, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.Guest
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListGuestsByInvitation(ctx, sqlc.ListGuestsByInvitationParams{
			InvitationID: invitationID, Limit: 500,
		})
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
		rows = []sqlc.Guest{}
	}
	return rows, nil
}

// ResolveGuestToken menukar token mentah menjadi tamu (hash SHA-256 dicari
// di DB). Dipakai penyaji publik untuk personalisasi. Dua jenis kredensial
// diterima, urutan tetap:
//  1. Token undangan utama tamu (guests.token_hash) — tautan yang
//     dibagikan owner secara manual.
//  2. Token tautan WA Blast (guest_link_tokens, migrasi 00016) — token
//     terpisah per blast; yang dicabut/kedaluwarsa tidak resolusi.
//
// Keduanya menghasilkan tamu yang sama; pemanggil tidak perlu tahu
// jenisnya. Kegagalan keduanya = satu pesan seragam (tanpa oracle jenis).
func (s *Service) ResolveGuestToken(ctx context.Context, token string) (sqlc.Guest, error) {
	if s.SystemPool == nil {
		return sqlc.Guest{}, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	if token == "" {
		return sqlc.Guest{}, fmt.Errorf("token kosong")
	}
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	q := sqlc.New(s.SystemPool)
	g, err := q.GetGuestByTokenHash(ctx, &hash)
	if err == nil {
		return g, nil
	}
	if err != pgx.ErrNoRows {
		return g, err
	}
	g, err = q.GetGuestByLinkTokenHash(ctx, hash)
	if err != nil {
		if err == pgx.ErrNoRows {
			return g, fmt.Errorf("token tamu tidak ditemukan")
		}
		return g, err
	}
	return g, nil
}

// ---------- RSVP & ucapan (owner) ----------

// ListRSVPs mengambil RSVP undangan (terbaru dulu).
func (s *Service) ListRSVPs(ctx context.Context, userID, invitationID uuid.UUID) ([]sqlc.Rsvp, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.Rsvp
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListRSVPsByInvitation(ctx, sqlc.ListRSVPsByInvitationParams{
			InvitationID: invitationID, Limit: 200,
		})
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
		rows = []sqlc.Rsvp{}
	}
	return rows, nil
}

// ListWishesOwner mengambil SEMUA ucapan (termasuk yang masih di-review).
func (s *Service) ListWishesOwner(ctx context.Context, userID, invitationID uuid.UUID) ([]sqlc.Wish, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var rows []sqlc.Wish
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		r, err := q.ListWishesByInvitation(ctx, sqlc.ListWishesByInvitationParams{
			InvitationID: invitationID, Limit: 200,
		})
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
		rows = []sqlc.Wish{}
	}
	return rows, nil
}

// SetWishVisible menerbitkan (false) / menyembunyikan (true) satu ucapan.
// Terbitkan = is_hidden=false.
func (s *Service) SetWishVisible(ctx context.Context, userID, invitationID, wishID uuid.UUID, visible bool) (sqlc.Wish, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return sqlc.Wish{}, err
	}
	var out sqlc.Wish
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		w, err := q.GetWishByID(ctx, wishID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("ucapan tidak ditemukan")
			}
			return err
		}
		if w.InvitationID != invitationID {
			return fmt.Errorf("ucapan tidak ditemukan")
		}
		// is_hidden=true berarti disembunyikan (belum diterbitkan).
		n, err := q.SetWishHidden(ctx, sqlc.SetWishHiddenParams{
			ID: wishID, IsHidden: !visible, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("ucapan tidak ditemukan")
		}
		out = w
		out.IsHidden = !visible
		return nil
	})
	if err != nil {
		return sqlc.Wish{}, err
	}
	s.audit(ctx, &userID, "invitation.wish_moderated", "wish", wishID.String(), map[string]any{"visible": visible})
	return out, nil
}

// ---------- Submisi publik (dipakai internal/public) ----------

// RSVPInput adalah isi form RSVP publik.
type RSVPInput struct {
	Name       string `json:"name"`
	Attendance string `json:"attendance"` // attending | declined (constraint DB 00002)
	GuestCount int    `json:"guest_count"`
	Token      string `json:"token,omitempty"` // alternatif ?t= di query
	// TurnstileToken adalah token sekali pakai gerbang B-2 (action
	// public_rsvp). Opsional di skema agar mode nonaktif dev tetap
	// jalan; diverifikasi fail-closed di handler publik bila
	// Turnstile aktif (production selalu).
	TurnstileToken string `json:"turnstile_token,omitempty"`
}

// SubmitRSVP mencatat RSVP publik (upsert per nama ternormalisasi —
// anti-ganda seperti proyek riset). Undangan harus published & belum
// kedaluwarsa. Gerbang Turnstile B-2 (action public_rsvp) +
// limiter per-(undangan, IP) ditegakkan di lapisan handler publik
// sebelum fungsi ini dipanggil.
func (s *Service) SubmitRSVP(ctx context.Context, inv sqlc.Invitation, guestID *uuid.UUID, in RSVPInput) (sqlc.Rsvp, error) {
	if inv.Status != "published" {
		return sqlc.Rsvp{}, fmt.Errorf("undangan tidak tersedia")
	}
	if inv.ExpiresAt != nil && inv.ExpiresAt.Before(time.Now()) {
		return sqlc.Rsvp{}, fmt.Errorf("undangan tidak tersedia")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return sqlc.Rsvp{}, fmt.Errorf("nama 1-120 karakter")
	}
	att := in.Attendance
	// Selaras constraint DB rsvps_attendance_check (fondasi 00002).
	if att != "attending" && att != "declined" {
		return sqlc.Rsvp{}, fmt.Errorf("attendance harus attending/declined")
	}
	count := in.GuestCount
	if count < 1 {
		count = 1
	}
	if count > 20 {
		return sqlc.Rsvp{}, fmt.Errorf("jumlah tamu maksimal 20")
	}
	q := sqlc.New(s.SystemPool)
	row, err := q.UpsertRSVP(ctx, sqlc.UpsertRSVPParams{
		InvitationID:   inv.ID,
		GuestID:        uuidToPgtypeOrNull(guestID),
		NormalizedName: validate.NormalizeName(name),
		Name:           name,
		Attendance:     att,
		GuestCount:     int32(count),
	})
	if err != nil {
		return sqlc.Rsvp{}, err
	}
	return row, nil
}

// WishInput adalah isi form ucapan publik.
type WishInput struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Token   string `json:"token,omitempty"` // alternatif ?t= di query
	// TurnstileToken: token sekali pakai gerbang B-2 (action
	// public_wish) — lihat RSVPInput.TurnstileToken.
	TurnstileToken string `json:"turnstile_token,omitempty"`
}

// SubmitWish mencatat ucapan publik — SELALU masuk Review (is_hidden=true),
// tidak langsung tayang (temuan Viding, PRD-v2 §5.5).
func (s *Service) SubmitWish(ctx context.Context, inv sqlc.Invitation, guestID *uuid.UUID, in WishInput) (sqlc.Wish, error) {
	if inv.Status != "published" {
		return sqlc.Wish{}, fmt.Errorf("undangan tidak tersedia")
	}
	if inv.ExpiresAt != nil && inv.ExpiresAt.Before(time.Now()) {
		return sqlc.Wish{}, fmt.Errorf("undangan tidak tersedia")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return sqlc.Wish{}, fmt.Errorf("nama 1-120 karakter")
	}
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len(msg) > 1000 {
		return sqlc.Wish{}, fmt.Errorf("ucapan 1-1000 karakter")
	}
	q := sqlc.New(s.SystemPool)
	return q.CreateWish(ctx, sqlc.CreateWishParams{
		InvitationID: inv.ID,
		GuestID:      uuidToPgtypeOrNull(guestID),
		Name:         name,
		Message:      msg,
		HasLink:      validate.HasLink(msg),
	})
}

// ListWishesPublic mengambil ucapan yang sudah diterbitkan owner.
func (s *Service) ListWishesPublic(ctx context.Context, inv sqlc.Invitation, limit int) ([]sqlc.Wish, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	q := sqlc.New(s.SystemPool)
	rows, err := q.ListWishesPublic(ctx, sqlc.ListWishesPublicParams{
		InvitationID: inv.ID, Limit: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []sqlc.Wish{}
	}
	return rows, nil
}

// GetRSVPByGuest mengambil RSVP tamu bertoken (untuk prefill form).
func (s *Service) GetRSVPByGuest(ctx context.Context, invitationID, guestID uuid.UUID) (sqlc.Rsvp, bool, error) {
	q := sqlc.New(s.SystemPool)
	rows, err := q.ListRSVPsByInvitation(ctx, sqlc.ListRSVPsByInvitationParams{
		InvitationID: invitationID, Limit: 500,
	})
	if err != nil {
		return sqlc.Rsvp{}, false, err
	}
	for _, r := range rows {
		if r.GuestID.Valid && r.GuestID.Bytes == guestID {
			return r, true, nil
		}
	}
	return sqlc.Rsvp{}, false, nil
}

func uuidToPgtypeOrNull(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}
