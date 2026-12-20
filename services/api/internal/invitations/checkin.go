package invitations

// QR check-in dasar (PRD-v2 §5.7): token QR per tamu, TERPISAH dari token
// undangan (kolom guests.qr_token_hash, migrasi 00012) — token QR bisa
// dicabut/diganti tanpa mengubah tautan undangan tamu. Token ≥128-bit
// (16 byte crypto/rand), disimpan hanya sebagai hash SHA-256; token mentah
// HANYA dikembalikan sekali saat generate.
//
// Auth check-in ada dua jalur: sesi owner di dashboard, dan sesi usher
// terbatas dari PIN acara per undangan (gelombang 2, usher.go) untuk
// penerima tamu yang bukan owner. Keduanya bermuara ke checkInAs yang
// sama dalam konteks tenant owner; jalur usher hanya masuk setelah sesi
// usher tervalidasi dan undangannya diturunkan dari sesi itu.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
)

var qrTokenRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// QRToken adalah token QR baru beserta payload QR-nya. Token mentah HANYA
// ada di respons ini — tidak pernah disimpan, hanya hash SHA-256-nya.
type QRToken struct {
	GuestID string `json:"guest_id"`
	Token   string `json:"token"`
	Payload string `json:"payload"` // isi QR yang dipindai scanner
}

// QRInfo adalah status token QR tamu (tanpa token mentah).
type QRInfo struct {
	GuestID     string  `json:"guest_id"`
	Issued      bool    `json:"issued"`
	CheckedInAt *string `json:"checked_in_at,omitempty"`
}

// CheckInResult adalah hasil pemindaian QR.
type CheckInResult struct {
	GuestID          string `json:"guest_id"`
	Name             string `json:"name"`
	CheckedInAt      string `json:"checked_in_at"`
	AlreadyCheckedIn bool   `json:"already_checked_in"`
}

// CheckinList adalah daftar kehadiran + hitungan.
type CheckinList struct {
	Items     []sqlc.Guest `json:"items"`
	Total     int64        `json:"total_guests"`
	CheckedIn int64        `json:"checked_in"`
}

// GenerateQRToken membuat (atau mengganti) token QR untuk satu tamu.
// Membutuhkan fitur qr_checkin di paket (Tingkat 2+). Token lama langsung
// tidak berlaku karena hash-nya tertimpa.
func (s *Service) GenerateQRToken(ctx context.Context, userID, invitationID, guestID uuid.UUID) (*QRToken, error) {
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	// Fitur QR check-in adalah Tingkat 2+ (limits qr_checkin).
	if err := s.requireQRCheckin(ctx, userID, inv); err != nil {
		return nil, err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, fmt.Errorf("gagal membuat token QR: %w", err)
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
		n, err := q.UpdateGuestQRTokenHash(ctx, sqlc.UpdateGuestQRTokenHashParams{
			ID: guestID, QrTokenHash: &tokenHash, InvitationID: invitationID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("tamu tidak ditemukan")
		}
		g.QrTokenHash = &tokenHash
		guest = g
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "guest.qr_issued", "guest", guestID.String(), map[string]any{"invitation_id": invitationID.String()})
	_ = guest
	return &QRToken{GuestID: guestID.String(), Token: raw, Payload: s.qrPayload(raw)}, nil
}

// GetQRInfo mengambil status token QR tamu (tanpa token mentah).
func (s *Service) GetQRInfo(ctx context.Context, userID, invitationID, guestID uuid.UUID) (*QRInfo, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var out *QRInfo
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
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
		info := &QRInfo{GuestID: guestID.String(), Issued: g.QrTokenHash != nil}
		if g.CheckedInAt != nil {
			ts := g.CheckedInAt.Format("2006-01-02T15:04:05Z07:00")
			info.CheckedInAt = &ts
		}
		out = info
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CheckIn menandai tamu hadir dari token QR hasil pindaian. Idempoten:
// pindaian kedua (dan seterusnya) mengembalikan status yang sama dengan
// already_checked_in=true dan waktu check-in pertama — tidak ada
// hitungan ganda (PRD-v2 §5.7: scan mengubah status tepat satu kali).
// Token salah / tamu undangan lain -> 404 seragam (tidak membocorkan
// keberadaan token).
func (s *Service) CheckIn(ctx context.Context, userID, invitationID uuid.UUID, rawToken string) (*CheckInResult, error) {
	return s.checkInAs(ctx, userID, invitationID, rawToken, "owner")
}

// checkInAs adalah inti check-in bersama jalur owner dan usher; via
// hanya untuk audit ("owner" | "usher").
func (s *Service) checkInAs(ctx context.Context, userID, invitationID uuid.UUID, rawToken, via string) (*CheckInResult, error) {
	token := extractQRToken(rawToken)
	if !qrTokenRe.MatchString(token) {
		return nil, fmt.Errorf("token QR tidak ditemukan")
	}
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	var result *CheckInResult
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		g, err := q.GetGuestByQRTokenHash(ctx, &hash)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("token QR tidak ditemukan")
			}
			return err
		}
		if g.InvitationID != invitationID {
			return fmt.Errorf("token QR tidak ditemukan")
		}
		updated, err := q.MarkGuestCheckedIn(ctx, g.ID)
		if err != nil {
			if err == pgx.ErrNoRows {
				// Sudah check-in sebelumnya — kembalikan waktu pertama.
				cur, err := q.GetGuestByID(ctx, g.ID)
				if err != nil {
					return err
				}
				ts := ""
				if cur.CheckedInAt != nil {
					ts = cur.CheckedInAt.Format("2006-01-02T15:04:05Z07:00")
				}
				result = &CheckInResult{
					GuestID: g.ID.String(), Name: g.Name,
					CheckedInAt: ts, AlreadyCheckedIn: true,
				}
				return nil
			}
			return err
		}
		ts := ""
		if updated.CheckedInAt != nil {
			ts = updated.CheckedInAt.Format("2006-01-02T15:04:05Z07:00")
		}
		result = &CheckInResult{
			GuestID: g.ID.String(), Name: g.Name,
			CheckedInAt: ts, AlreadyCheckedIn: false,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !result.AlreadyCheckedIn {
		s.audit(ctx, &userID, "guest.checked_in", "guest", result.GuestID, map[string]any{"invitation_id": invitationID.String(), "via": via})
	}
	return result, nil
}

// ListCheckins mengambil tamu yang sudah check-in + hitungan kehadiran.
func (s *Service) ListCheckins(ctx context.Context, userID, invitationID uuid.UUID, limit, offset int) (*CheckinList, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	out := &CheckinList{Items: []sqlc.Guest{}}
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		rows, err := q.ListCheckedInGuests(ctx, sqlc.ListCheckedInGuestsParams{
			InvitationID: invitationID, Limit: int32(limit), Offset: int32(offset),
		})
		if err != nil {
			return err
		}
		total, err := q.CountGuestsByInvitation(ctx, invitationID)
		if err != nil {
			return err
		}
		checked, err := q.CountCheckedInByInvitation(ctx, invitationID)
		if err != nil {
			return err
		}
		out.Items = rows
		out.Total = total
		out.CheckedIn = checked
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out.Items == nil {
		out.Items = []sqlc.Guest{}
	}
	return out, nil
}

// requireQRCheckin memastikan paket undangan mengizinkan QR check-in.
func (s *Service) requireQRCheckin(ctx context.Context, userID uuid.UUID, inv sqlc.Invitation) error {
	if !inv.PackageID.Valid {
		return fmt.Errorf("undangan tidak memiliki paket")
	}
	var allowed bool
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
		if err != nil {
			return fmt.Errorf("paket tidak ditemukan")
		}
		allowed = media.ParseLimits(pkg.Limits).QRCheckin
		return nil
	})
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("paket tidak mendukung QR check-in")
	}
	return nil
}

// qrPayload adalah isi QR yang dipindai scanner dashboard. Scanner
// menerima URL lengkap ini atau token mentahnya (extractQRToken).
func (s *Service) qrPayload(raw string) string {
	base := strings.TrimSuffix(s.BaseURL, "/")
	if base == "" {
		return "/checkin?t=" + raw
	}
	return base + "/checkin?t=" + raw
}

// extractQRToken mengambil token dari input scanner: token mentah
// (32 hex) atau URL lengkap berisi ?t=<token>.
func extractQRToken(in string) string {
	in = strings.TrimSpace(in)
	if qrTokenRe.MatchString(in) {
		return in
	}
	if u, err := url.Parse(in); err == nil {
		if t := u.Query().Get("t"); t != "" {
			return strings.TrimSpace(t)
		}
		// Fallback: token di akhir path (/checkin/<token>).
		if parts := strings.Split(strings.Trim(u.Path, "/"), "/"); len(parts) > 0 {
			return parts[len(parts)-1]
		}
	}
	return in
}
