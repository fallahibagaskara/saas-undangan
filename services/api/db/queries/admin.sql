-- Query Panel Admin minimal (sprint Admin, PRD-v2 §5.2).
-- SEMUA query di file ini dijalankan lewat pool SISTEM (saas_worker) dari
-- layanan admin — bukan lewat konteks tenant api. Pembacaan lintas tenant
-- di sini disengaja (dukungan/refund/aktivasi manual) dan dijaga oleh gate
-- role admin + 2FA di lapisan handler, bukan oleh RLS.
-- audit_logs dibaca (SELECT) hanya oleh peran worker (migrasi 00013);
-- saas_api tetap tanpa SELECT (append-only, QA-06).

-- ---------- Daftar & detail user ----------

-- name: ListUsersAdmin :many
SELECT id, email, phone_e164, display_name, role, status, wa_suspended_at, created_at
FROM users
WHERE ($1::text = '' OR lower(email) LIKE '%' || lower($1) || '%' OR lower(display_name) LIKE '%' || lower($1) || '%')
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountUsersAdmin :one
SELECT count(*) FROM users
WHERE ($1::text = '' OR lower(email) LIKE '%' || lower($1) || '%' OR lower(display_name) LIKE '%' || lower($1) || '%');

-- name: GetUserAdminByID :one
SELECT id, email, phone_e164, display_name, role, status, wa_suspended_at, created_at
FROM users WHERE id = $1;

-- name: ListUserOrdersAdmin :many
SELECT * FROM orders WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: ListUserInvitationsAdmin :many
SELECT * FROM invitations WHERE owner_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: CountBlastsByOwnerAdmin :one
SELECT count(*) FROM wa_blasts WHERE owner_id = $1;

-- name: SumSentByOwnerAdmin :one
SELECT COALESCE(SUM(sent_count), 0)::bigint FROM wa_blasts WHERE owner_id = $1;

-- name: ClearUserWASuspended :execrows
-- Buka suspensi WA (panel admin, audit di lapisan layanan). Guard: hanya
-- bila memang tersuspensi — 0 baris = tidak ada yang dibuka.
UPDATE users SET wa_suspended_at = NULL, updated_at = now()
WHERE id = $1 AND wa_suspended_at IS NOT NULL;

-- ---------- Audit log (baca saja) ----------

-- name: ListAuditLogsAdmin :many
SELECT id, actor_user_id, action, target_type, target_id, ip, metadata, created_at
FROM audit_logs
WHERE ($1::text = '' OR action = $1)
  AND ($2::text = '' OR actor_user_id = $2::uuid)
ORDER BY id DESC
LIMIT $3 OFFSET $4;

-- name: CountAuditLogsAdmin :one
SELECT count(*) FROM audit_logs
WHERE ($1::text = '' OR action = $1)
  AND ($2::text = '' OR actor_user_id = $2::uuid);

-- ---------- Statistik platform ----------

-- name: CountAllUsers :one
SELECT count(*) FROM users;

-- name: CountPaidOrders :one
SELECT count(*) FROM orders WHERE status IN ('paid', 'fulfilled');

-- name: CountPublishedInvitations :one
SELECT count(*) FROM invitations WHERE status = 'published';

-- name: CountSentRecipients :one
SELECT count(*) FROM wa_blast_recipients WHERE status = 'sent';

-- ---------- Aksi order empat mata (refund / aktivasi manual) ----------

-- name: CreateOrderAction :one
INSERT INTO admin_order_actions (kind, order_id, requested_by, reason, status)
VALUES ($1, $2, $3, $4, 'pending')
RETURNING *;

-- name: GetOrderActionByID :one
SELECT * FROM admin_order_actions WHERE id = $1;

-- name: LockOrderActionByID :one
-- Kunci baris aksi untuk persetujuan/penolakan atomik (dua admin tidak bisa
-- mengeksekusi aksi yang sama bersamaan).
SELECT * FROM admin_order_actions WHERE id = $1 FOR UPDATE;

-- name: ListOrderActions :many
SELECT * FROM admin_order_actions
WHERE ($1::text = '' OR status = $1)
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountOrderActions :one
SELECT count(*) FROM admin_order_actions
WHERE ($1::text = '' OR status = $1);

-- name: UpdateOrderActionExecuted :execrows
-- Hanya pending yang boleh dieksekusi (idempotensi persetujuan ganda).
UPDATE admin_order_actions
SET status = 'executed', approved_by = $2, decided_at = now(), execution_note = $3, updated_at = now()
WHERE id = $1 AND status = 'pending';

-- name: UpdateOrderActionRejected :execrows
UPDATE admin_order_actions
SET status = 'rejected', approved_by = $2, decided_at = now(), execution_note = $3, updated_at = now()
WHERE id = $1 AND status = 'pending';

-- ---------- Eksekusi refund / aktivasi manual ----------

-- name: RefundOrder :execrows
-- fulfilled/paid -> refunded. Guard status: tidak ada transisi keluar dari
-- status final lain (expired/cancelled/refunded).
UPDATE orders SET status = 'refunded', updated_at = now()
WHERE id = $1 AND status IN ('paid', 'fulfilled');

-- name: SetPaymentRefunded :execrows
-- Hanya pembayaran sukses yang boleh ditandai refund.
UPDATE payments SET status = 'refunded', updated_at = now()
WHERE id = $1 AND status = 'success';

-- name: FulfillExpiredOrder :one
-- expired -> fulfilled (aktivasi manual atas late success: pembayaran sudah
-- sukses tapi order kedaluwarsa sebelum callback sempat memprosesnya).
-- Guard status + kunci baris di layanan = aktivasi tepat satu kali.
UPDATE orders SET status = 'fulfilled', paid_at = now(), updated_at = now()
WHERE id = $1 AND status = 'expired'
RETURNING *;

-- name: SuspendInvitationByID :execrows
-- Refund menangguhkan undangan terbit (tamu tidak lagi bisa membuka halaman).
UPDATE invitations SET status = 'suspended', updated_at = now()
WHERE id = $1 AND status = 'published';
