package invitations

// PIN usher untuk QR check-in (backlog gelombang 2, migrasi 00023):
// penerima tamu (usher/panitia) tidak lagi harus memakai sesi owner.
// Owner membuat PIN acara per undangan; usher masuk di halaman /usher
// dengan slug undangan + PIN dan mendapat sesi terbatas yang HANYA bisa
// check-in token QR + melihat kehadiran undangan itu.
//
// Keputusan desain:
//   - PIN dibuat server: 8 karakter dari alfabet 31 simbol tanpa karakter
//     ambigu (tanpa 0/O/1/I/L), ditampilkan sekali sebagai XXXX-XXXX,
//     disimpan hanya sebagai hash argon2id (auth.HashPIN). 31^8 ≈ 8,5e11
//     kombinasi; dipasangkan lockout DB (5 gagal -> kunci 15 menit per
//     undangan, akurat lintas IP/proses) + limiter IP kelas auth di HTTP,
//     brute force tidak realistis. PIN numerik 6 digit (1e6) ditolak:
//     terlalu kecil untuk kredensial yang slug-nya publik.
//   - Sesi usher opaque pola sesi owner: token acak 256-bit dikirim
//     sebagai Bearer, SHA-256-nya di DB, umur 12 jam (satu hari acara),
//     terikat pin_version — mengganti/menonaktifkan PIN menggugurkan
//     semua sesi lama seketika, termasuk balapan login-vs-ganti-PIN.
//   - Endpoint usher TIDAK menerima ID undangan dari klien: undangan
//     diturunkan dari sesi, jadi IDOR lintas undangan mustahil secara
//     struktural. Token QR tamu undangan lain tetap 404 seragam.
//   - Check-in/daftar kehadiran dieksekusi ulang lewat jalur tenant
//     owner (CheckIn/ListCheckins yang sama) SETELAH sesi usher
//     tervalidasi — tabel guests tidak diberi policy worker baru dan
//     RLS tenant tidak dilonggarkan sama sekali.
//   - Kegagalan login seragam (slug tidak ada / PIN belum dibuat / PIN
//     salah / terkunci / paket tidak mendukung / undangan suspended):
//     satu pesan 401 yang sama, dan jalur tanpa baris PIN tetap
//     menjalankan verifikasi argon2id dummy agar timing tidak menjadi
//     oracle keberadaan. PIN/token tidak pernah masuk log/audit mentah.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
)

const (
	// UsherSessionTTL adalah umur sesi usher: cukup untuk satu hari acara
	// (persiapan pagi sampai resepsi malam), tidak lebih.
	UsherSessionTTL = 12 * time.Hour

	usherPINLength       = 8
	usherPINMaxFailures  = 5
	usherPINLockDuration = 15 * time.Minute
)

// Alfabet PIN: huruf+angka tanpa karakter ambigu 0/O/1/I/L (31 simbol).
const usherPINAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

var (
	// ErrUsherLoginInvalid adalah SATU-SATUNYA error kegagalan login
	// usher yang terlihat klien (anti-oracle).
	ErrUsherLoginInvalid = errors.New("slug atau PIN tidak valid")
	// ErrUsherSessionInvalid untuk token sesi usher yang tidak dikenal,
	// kedaluwarsa, atau sudah dicabut (PIN diganti/dinonaktifkan).
	ErrUsherSessionInvalid = errors.New("sesi usher tidak valid atau sudah berakhir")
)

// UsherPINStatus adalah status PIN usher untuk owner (tanpa PIN/hash).
type UsherPINStatus struct {
	Active         bool    `json:"active"`
	CreatedAt      *string `json:"created_at,omitempty"`
	UpdatedAt      *string `json:"updated_at,omitempty"`
	LockedUntil    *string `json:"locked_until,omitempty"`
	ActiveSessions int64   `json:"active_sessions"`
}

// UsherPINCreated adalah PIN baru — mentah HANYA di respons ini, sekali.
type UsherPINCreated struct {
	PIN    string         `json:"pin"` // format tampilan XXXX-XXXX
	Status UsherPINStatus `json:"status"`
}

// UsherLoginResult adalah sesi usher baru beserta undangan terikatnya.
type UsherLoginResult struct {
	Token        string `json:"token"`
	ExpiresAt    string `json:"expires_at"`
	InvitationID string `json:"invitation_id"`
	Slug         string `json:"slug"`
	Title        string `json:"title"`
}

func formatTS(t time.Time) string { return t.Format("2006-01-02T15:04:05Z07:00") }

func pinStatus(row sqlc.UsherPin, activeSessions int64) UsherPINStatus {
	created, updated := formatTS(row.CreatedAt), formatTS(row.UpdatedAt)
	st := UsherPINStatus{
		Active: true, CreatedAt: &created, UpdatedAt: &updated,
		ActiveSessions: activeSessions,
	}
	if row.LockedUntil != nil && row.LockedUntil.After(time.Now()) {
		locked := formatTS(*row.LockedUntil)
		st.LockedUntil = &locked
	}
	return st
}

// generateUsherPIN membuat PIN acak seragam (rejection sampling agar
// tidak ada bias modulo) dalam bentuk ternormalisasi (tanpa tanda hubung).
func generateUsherPIN() (string, error) {
	var b strings.Builder
	buf := make([]byte, 16)
	for b.Len() < usherPINLength {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("gagal membuat PIN usher: %w", err)
		}
		for _, c := range buf {
			// 248 = 31*8: byte di atasnya dibuang agar seragam.
			if c >= 248 {
				continue
			}
			b.WriteByte(usherPINAlphabet[int(c)%len(usherPINAlphabet)])
			if b.Len() == usherPINLength {
				break
			}
		}
	}
	return b.String(), nil
}

// formatUsherPIN menampilkan PIN sebagai XXXX-XXXX agar mudah dibacakan.
func formatUsherPIN(pin string) string {
	if len(pin) != usherPINLength {
		return pin
	}
	return pin[:4] + "-" + pin[4:]
}

// normalizeUsherPIN menerima masukan usher apa adanya (huruf kecil, ada/
// tanpa tanda hubung/spasi) dan mengembalikan bentuk kanonis.
func normalizeUsherPIN(in string) string {
	in = strings.ToUpper(strings.TrimSpace(in))
	in = strings.ReplaceAll(in, "-", "")
	in = strings.ReplaceAll(in, " ", "")
	return in
}

func validUsherPINFormat(pin string) bool {
	if len(pin) != usherPINLength {
		return false
	}
	for i := 0; i < len(pin); i++ {
		if !strings.ContainsRune(usherPINAlphabet, rune(pin[i])) {
			return false
		}
	}
	return true
}

// ---------- Owner: kelola PIN ----------

// GetUsherPINStatus mengambil status PIN usher undangan milik owner.
func (s *Service) GetUsherPINStatus(ctx context.Context, userID, invitationID uuid.UUID) (*UsherPINStatus, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	st := &UsherPINStatus{Active: false}
	err := db.WithTenantRead(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		row, err := q.GetUsherPinByInvitation(ctx, invitationID)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		n, err := q.CountActiveUsherSessions(ctx, invitationID)
		if err != nil {
			return err
		}
		*st = pinStatus(row, n)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}

// CreateUsherPIN membuat PIN usher baru (atau mengganti yang lama —
// sesi usher lama langsung gugur). Butuh fitur qr_checkin di paket,
// sama seperti generate token QR. PIN mentah hanya dikembalikan di sini.
func (s *Service) CreateUsherPIN(ctx context.Context, userID, invitationID uuid.UUID) (*UsherPINCreated, error) {
	inv, err := s.Get(ctx, userID, invitationID)
	if err != nil {
		return nil, err
	}
	if err := s.requireQRCheckin(ctx, userID, inv); err != nil {
		return nil, err
	}
	pin, err := generateUsherPIN()
	if err != nil {
		return nil, err
	}
	hash, err := auth.HashPIN(pin)
	if err != nil {
		return nil, fmt.Errorf("gagal meng-hash PIN usher: %w", err)
	}
	var row sqlc.UsherPin
	replaced := false
	err = db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		if _, err := q.GetUsherPinByInvitation(ctx, invitationID); err == nil {
			replaced = true
		} else if err != pgx.ErrNoRows {
			return err
		}
		r, err := q.UpsertUsherPin(ctx, sqlc.UpsertUsherPinParams{
			InvitationID: invitationID, PinHash: hash,
		})
		if err != nil {
			return err
		}
		row = r
		// Cabut sesi lama eksplisit (version naik sudah menggugurkannya
		// di resolusi; menghapus barisnya membuat pencabutan kasatmata).
		return q.DeleteUsherSessionsByInvitation(ctx, invitationID)
	})
	if err != nil {
		return nil, err
	}
	s.audit(ctx, &userID, "invitation.usher_pin_created", "invitation", invitationID.String(),
		map[string]any{"invitation_id": invitationID.String(), "replaced": replaced})
	return &UsherPINCreated{PIN: formatUsherPIN(pin), Status: pinStatus(row, 0)}, nil
}

// DisableUsherPIN menonaktifkan PIN usher + mencabut semua sesinya.
// Idempoten: menonaktifkan PIN yang sudah tidak ada bukan error.
func (s *Service) DisableUsherPIN(ctx context.Context, userID, invitationID uuid.UUID) (*UsherPINStatus, error) {
	if _, err := s.Get(ctx, userID, invitationID); err != nil {
		return nil, err
	}
	var deleted int64
	err := db.WithTenantTx(ctx, s.Pool, userID, func(q *sqlc.Queries) error {
		n, err := q.DeleteUsherPin(ctx, invitationID)
		if err != nil {
			return err
		}
		deleted = n
		return q.DeleteUsherSessionsByInvitation(ctx, invitationID)
	})
	if err != nil {
		return nil, err
	}
	if deleted > 0 {
		s.audit(ctx, &userID, "invitation.usher_pin_disabled", "invitation", invitationID.String(),
			map[string]any{"invitation_id": invitationID.String()})
	}
	return &UsherPINStatus{Active: false}, nil
}

// ---------- Usher: login + sesi terbatas ----------

// dummyPINHash adalah hash argon2id sekali-hitung untuk verifikasi dummy
// pada jalur login yang tidak punya baris PIN (anti-oracle timing).
var dummyPINHash = sync.OnceValue(func() string {
	h, err := auth.HashPIN("PIN-DUMMY0")
	if err != nil {
		return ""
	}
	return h
})

func dummyVerifyPIN(pin string) {
	_ = auth.VerifyPassword(dummyPINHash(), pin)
}

// packageAllowsQRCheckin memeriksa gate paket lewat pool sistem (jalur
// usher tidak punya konteks tenant owner).
func packageAllowsQRCheckin(ctx context.Context, q *sqlc.Queries, inv sqlc.Invitation) bool {
	if !inv.PackageID.Valid {
		return false
	}
	pkg, err := q.GetPackageByID(ctx, inv.PackageID.Bytes)
	if err != nil {
		return false
	}
	return media.ParseLimits(pkg.Limits).QRCheckin
}

func invitationUsableForUsher(inv sqlc.Invitation) bool {
	if inv.Status == "suspended" {
		return false
	}
	if inv.ExpiresAt != nil && time.Now().After(*inv.ExpiresAt) {
		return false
	}
	return true
}

// UsherLogin menukar slug + PIN menjadi sesi usher terbatas. Semua
// kegagalan kredensial menghasilkan ErrUsherLoginInvalid yang sama.
func (s *Service) UsherLogin(ctx context.Context, slug, pin string) (*UsherLoginResult, error) {
	if s.SystemPool == nil {
		return nil, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	pin = normalizeUsherPIN(pin)
	q := sqlc.New(s.SystemPool)

	inv, err := q.GetInvitationBySlug(ctx, slug)
	if err != nil {
		dummyVerifyPIN(pin)
		if err == pgx.ErrNoRows {
			return nil, ErrUsherLoginInvalid
		}
		return nil, err
	}
	row, err := q.GetUsherPinByInvitation(ctx, inv.ID)
	if err != nil {
		dummyVerifyPIN(pin)
		if err == pgx.ErrNoRows {
			return nil, ErrUsherLoginInvalid
		}
		return nil, err
	}
	if !invitationUsableForUsher(inv) || !packageAllowsQRCheckin(ctx, q, inv) {
		dummyVerifyPIN(pin)
		return nil, ErrUsherLoginInvalid
	}
	if row.LockedUntil != nil && row.LockedUntil.After(time.Now()) {
		// Terkunci: PIN benar pun ditolak dengan pesan yang sama;
		// owner melihat locked_until di status dan bisa mengganti PIN
		// (mereset lockout) bila usher sah yang terkunci.
		dummyVerifyPIN(pin)
		return nil, ErrUsherLoginInvalid
	}
	if !validUsherPINFormat(pin) || !auth.VerifyPassword(row.PinHash, pin) {
		if validUsherPINFormat(pin) {
			updated, ferr := q.RecordUsherPinFailure(ctx, sqlc.RecordUsherPinFailureParams{
				InvitationID: inv.ID, PinHash: row.PinHash,
				Threshold:   usherPINMaxFailures,
				LockSeconds: int32(usherPINLockDuration / time.Second),
			})
			if ferr == nil && updated.LockedUntil != nil && updated.LockedUntil.After(time.Now()) {
				s.audit(ctx, &inv.OwnerID, "invitation.usher_pin_locked", "invitation", inv.ID.String(),
					map[string]any{"invitation_id": inv.ID.String()})
			}
		} else {
			dummyVerifyPIN(pin)
		}
		return nil, ErrUsherLoginInvalid
	}

	// PIN benar.
	_ = q.ResetUsherPinFailures(ctx, sqlc.ResetUsherPinFailuresParams{
		InvitationID: inv.ID, PinHash: row.PinHash,
	})
	_ = q.DeleteExpiredUsherSessions(ctx, inv.ID)
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("gagal membuat sesi usher: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	sum := sha256.Sum256([]byte(token))
	expires := time.Now().Add(UsherSessionTTL)
	if _, err := q.CreateUsherSession(ctx, sqlc.CreateUsherSessionParams{
		InvitationID: inv.ID,
		TokenHash:    hex.EncodeToString(sum[:]),
		PinVersion:   row.Version,
		ExpiresAt:    expires,
	}); err != nil {
		return nil, err
	}
	s.audit(ctx, &inv.OwnerID, "invitation.usher_login", "invitation", inv.ID.String(),
		map[string]any{"invitation_id": inv.ID.String(), "via": "usher"})
	return &UsherLoginResult{
		Token: token, ExpiresAt: formatTS(expires),
		InvitationID: inv.ID.String(), Slug: inv.Slug, Title: inv.Title,
	}, nil
}

// resolveUsherSession memvalidasi token sesi usher dan mengembalikan
// undangan terikatnya. Sesi gugur bila: token tidak dikenal, kedaluwarsa,
// PIN sudah diganti (version beda) / dinonaktifkan (baris PIN hilang),
// undangan suspended/kedaluwarsa, atau paket tidak lagi mendukung.
func (s *Service) resolveUsherSession(ctx context.Context, rawToken string) (sqlc.Invitation, sqlc.UsherSession, error) {
	if s.SystemPool == nil {
		return sqlc.Invitation{}, sqlc.UsherSession{}, fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || len(rawToken) > 128 {
		return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
	}
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])
	q := sqlc.New(s.SystemPool)
	sess, err := q.GetUsherSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if err == pgx.ErrNoRows {
			return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
		}
		return sqlc.Invitation{}, sqlc.UsherSession{}, err
	}
	if time.Now().After(sess.ExpiresAt) {
		_, _ = q.DeleteUsherSessionByTokenHash(ctx, tokenHash)
		return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
	}
	row, err := q.GetUsherPinByInvitation(ctx, sess.InvitationID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
		}
		return sqlc.Invitation{}, sqlc.UsherSession{}, err
	}
	if row.Version != sess.PinVersion {
		return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
	}
	inv, err := q.GetInvitationByID(ctx, sess.InvitationID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
		}
		return sqlc.Invitation{}, sqlc.UsherSession{}, err
	}
	if !invitationUsableForUsher(inv) || !packageAllowsQRCheckin(ctx, q, inv) {
		return sqlc.Invitation{}, sqlc.UsherSession{}, ErrUsherSessionInvalid
	}
	return inv, sess, nil
}

// UsherMe mengembalikan undangan terikat sesi (untuk memulihkan halaman
// usher setelah refresh tanpa login ulang).
func (s *Service) UsherMe(ctx context.Context, rawToken string) (*UsherLoginResult, error) {
	inv, sess, err := s.resolveUsherSession(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	return &UsherLoginResult{
		ExpiresAt:    formatTS(sess.ExpiresAt),
		InvitationID: inv.ID.String(), Slug: inv.Slug, Title: inv.Title,
	}, nil
}

// UsherCheckIn menandai tamu hadir lewat sesi usher. Undangan berasal
// dari sesi — token QR undangan lain menghasilkan 404 seragam yang sama
// seperti jalur owner.
func (s *Service) UsherCheckIn(ctx context.Context, rawToken, qrToken string) (*CheckInResult, error) {
	inv, _, err := s.resolveUsherSession(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	return s.checkInAs(ctx, inv.OwnerID, inv.ID, qrToken, "usher")
}

// UsherListCheckins adalah daftar kehadiran + hitungan untuk usher.
func (s *Service) UsherListCheckins(ctx context.Context, rawToken string, limit, offset int) (*CheckinList, error) {
	inv, _, err := s.resolveUsherSession(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	return s.ListCheckins(ctx, inv.OwnerID, inv.ID, limit, offset)
}

// UsherLogout mencabut sesi usher sendiri. Idempoten dan tanpa oracle:
// token tidak dikenal pun dianggap berhasil.
func (s *Service) UsherLogout(ctx context.Context, rawToken string) error {
	if s.SystemPool == nil {
		return fmt.Errorf("pool sistem tidak dikonfigurasi")
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || len(rawToken) > 128 {
		return nil
	}
	sum := sha256.Sum256([]byte(rawToken))
	_, err := sqlc.New(s.SystemPool).DeleteUsherSessionByTokenHash(ctx, hex.EncodeToString(sum[:]))
	return err
}
