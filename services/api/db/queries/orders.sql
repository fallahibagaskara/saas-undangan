-- Query order, paket & pembayaran Duitku (sprint Duitku, PRD-v2 §5.3).
-- Uang selalu bigint rupiah. Nominal dari client TIDAK PERNAH dipercaya:
-- harga selalu dihitung ulang server dari packages.

-- ---------- Katalog paket (publik, read-only) ----------

-- name: GetPackageByCode :one
SELECT * FROM packages WHERE code = $1 AND is_active;

-- name: ListActivePackages :many
SELECT * FROM packages WHERE is_active ORDER BY sort_order, code;

-- ---------- Order ----------

-- name: CreateOrder :one
INSERT INTO orders (public_code, user_id, package_id, package_snapshot, amount_idr, status, expires_at)
VALUES ($1, $2, $3, $4, $5, 'draft', $6)
RETURNING *;

-- name: GetOrderByID :one
SELECT * FROM orders WHERE id = $1;

-- name: GetOrderByPublicCode :one
-- Dipakai jalur sistem (callback/rekonsiliasi, peran worker) — tanpa konteks tenant.
SELECT * FROM orders WHERE public_code = $1;

-- name: LockOrderByID :one
-- Kunci baris order untuk transisi status atomik (callback berlomba / rekonsiliasi).
SELECT * FROM orders WHERE id = $1 FOR UPDATE;

-- name: MarkOrderPending :execrows
-- draft -> pending_payment setelah transaksi POP Duitku berhasil dibuat.
-- Guard status di WHERE: hanya draft yang boleh maju (tidak ada transisi mundur).
UPDATE orders SET status = 'pending_payment', expires_at = $2, updated_at = now()
WHERE id = $1 AND status = 'draft';

-- name: FulfillOrder :one
-- pending_payment -> fulfilled dalam transaksi yang sama dengan pencatatan
-- pembayaran sukses. Guard status di WHERE + kunci baris = aktivasi tepat
-- satu kali walau dua callback berlomba.
UPDATE orders SET status = 'fulfilled', paid_at = now(), updated_at = now()
WHERE id = $1 AND status = 'pending_payment'
RETURNING *;

-- name: CancelOrder :execrows
-- pending_payment -> cancelled (pembayaran gagal final dari re-query) atau
-- draft -> cancelled (kompensasi saat pembuatan POP gagal). Guard status di
-- WHERE: hanya draft/pending_payment yang boleh dibatalkan — tidak ada
-- transisi keluar dari status final (fulfilled/expired/cancelled/refunded).
UPDATE orders SET status = 'cancelled', updated_at = now()
WHERE id = $1 AND status IN ('draft', 'pending_payment');

-- name: ExpireOrder :execrows
-- pending_payment -> expired (melewati batas bayar 24 jam).
UPDATE orders SET status = 'expired', updated_at = now()
WHERE id = $1 AND status = 'pending_payment';

-- name: CancelStaleDrafts :exec
-- Draft yang tidak pernah mencapai POP (pembuatan transaksi gagal / user
-- batal) dibatalkan setelah 24 jam agar tidak menumpuk.
UPDATE orders SET status = 'cancelled', updated_at = now()
WHERE status = 'draft' AND created_at < now() - interval '24 hours';

-- name: ListDueExpiredOrders :many
-- Order pending_payment yang melewati expires_at — untuk job kedaluwarsa.
SELECT * FROM orders
WHERE status = 'pending_payment' AND expires_at IS NOT NULL AND expires_at < now()
ORDER BY expires_at ASC
LIMIT $1;

-- name: ListPendingOrdersForReconcile :many
-- Order pending_payment berumur >10 menit — untuk job rekonsiliasi (re-query
-- transactionStatus). Batas jumlah per jalan agar tidak menabrak rate-limit
-- Duitku pada transactionStatus.
SELECT * FROM orders
WHERE status = 'pending_payment' AND created_at < now() - interval '10 minutes'
ORDER BY created_at ASC
LIMIT $1;

-- name: ListOrdersByUser :many
-- Dipakai dalam transaksi tenant (app.user_id) — RLS turut menegakkan.
SELECT * FROM orders WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: CountOrdersByUser :one
SELECT count(*) FROM orders WHERE user_id = $1;

-- ---------- Pembayaran ----------

-- name: CreatePayment :one
INSERT INTO payments (order_id, provider, amount_idr, status)
VALUES ($1, 'duitku', $2, 'initiated')
RETURNING *;

-- name: GetLatestPaymentByOrder :one
SELECT * FROM payments WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1;

-- name: SetPaymentPending :execrows
-- Transaksi POP dibuat: simpan reference Duitku, status pending.
UPDATE payments SET status = 'pending', gateway_tx_id = $2, updated_at = now()
WHERE id = $1 AND status = 'initiated';

-- name: SetPaymentSuccess :execrows
-- Guard status: hanya initiated/pending yang boleh menjadi success.
-- Dipadukan dengan index unik parsial payments_success_per_order_uidx
-- (migrasi 00005) + kunci baris order: tiga lapis penegak satu-fulfillment.
UPDATE payments SET status = 'success', gateway_tx_id = $2, method_code = $3, updated_at = now()
WHERE id = $1 AND status IN ('initiated', 'pending');

-- name: SetPaymentFailed :execrows
UPDATE payments SET status = 'failed', updated_at = now()
WHERE id = $1 AND status IN ('initiated', 'pending');

-- ---------- Ledger webhook (idempotensi callback) ----------

-- name: InsertWebhookEvent :one
-- ON CONFLICT DO NOTHING: event duplikat mengembalikan ErrNoRows (sqlc :one)
-- sehingga pemanggil tahu ini duplikat TANPA memproses ulang.
INSERT INTO webhook_events (gateway, event_key, payload)
VALUES ($1, $2, $3)
ON CONFLICT (gateway, event_key) DO NOTHING
RETURNING id;

-- name: MarkWebhookProcessed :exec
UPDATE webhook_events SET processed_at = now() WHERE id = $1;
