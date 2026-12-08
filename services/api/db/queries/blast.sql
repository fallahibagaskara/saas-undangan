-- Query WA Blast (PRD-v2 §5.8, sprint WA/QR).
-- Tabel fondasi wa_blasts / wa_blast_recipients dari 00002; kolom kategori /
-- bahasa / total / skipped / attempts dari 00012. Semua akses tenant lewat
-- db.WithTenantTx / WithTenantRead (konteks RLS app.user_id); jalur worker
-- (River) memakai pool sistem + policy worker 00012.

-- ---------- Blast ----------

-- name: CreateBlast :one
INSERT INTO wa_blasts (invitation_id, owner_id, template_name, category, language, status, quota_reserved, total, skipped_count)
VALUES ($1, $2, $3, $4, $5, 'queued', $6, $7, $8)
RETURNING *;

-- name: GetBlast :one
SELECT * FROM wa_blasts WHERE id = $1;

-- name: ListBlastsByInvitation :many
SELECT * FROM wa_blasts WHERE invitation_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: CountBlastsByInvitation :one
-- Total keseluruhan blast satu undangan (dipakai paginasi daftar blast;
-- QA-BLAST-01: total harus jumlah semua blast, bukan ukuran halaman).
SELECT count(*) FROM wa_blasts WHERE invitation_id = $1;

-- name: LockInvitationForBlast :one
-- Kunci baris undangan agar dua blast bersamaan tidak sama-sama melewati
-- batas kuota (PRD-v2 §5.8: uji konkurensi). Dipakai di dalam transaksi
-- pembuatan blast; RLS tenant tetap berlaku.
SELECT * FROM invitations WHERE id = $1 FOR UPDATE;

-- name: UpdateBlastCounts :execrows
-- Tambah hitungan terkirim/gagal secara atomik (dipanggil worker per pesan).
UPDATE wa_blasts SET sent_count = sent_count + $2, failed_count = failed_count + $3, updated_at = now()
WHERE id = $1;

-- name: SetBlastStatus :execrows
-- Ubah status blast (queued -> sending saat pesan pertama diproses).
UPDATE wa_blasts SET status = $2, updated_at = now()
WHERE id = $1;

-- name: LockBlastForUpdate :one
-- Kunci baris blast untuk finalisasi (dua worker yang menyelesaikan pesan
-- terakhir bersamaan tidak boleh finalisasi ganda).
SELECT * FROM wa_blasts WHERE id = $1 FOR UPDATE;

-- name: FinalizeBlast :one
-- Tandai blast selesai (done / partially_failed / failed) + waktu selesai.
UPDATE wa_blasts SET status = $2, completed_at = now(), updated_at = now()
WHERE id = $1
RETURNING *;

-- ---------- Recipient ----------

-- name: CreateBlastRecipient :one
INSERT INTO wa_blast_recipients (blast_id, guest_id, phone_e164)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetBlastRecipient :one
SELECT * FROM wa_blast_recipients WHERE id = $1;

-- name: SetRecipientLinkToken :execrows
-- Simpan token tautan personal TERENKRIPSI (AES-256-GCM, migrasi 00016)
-- pada recipient. Dipanggil di transaksi pembuatan blast yang sama,
-- sebelum job kirim diantrekan; worker mendekripsinya saat menyusun pesan.
UPDATE wa_blast_recipients SET link_token_enc = $2 WHERE id = $1;

-- name: ListBlastRecipients :many
SELECT * FROM wa_blast_recipients WHERE blast_id = $1 ORDER BY created_at LIMIT $2 OFFSET $3;

-- name: CountRecipientsByStatus :one
SELECT count(*) FROM wa_blast_recipients WHERE blast_id = $1 AND status = $2;

-- name: CountConsumedQuotaByInvitation :one
-- Kuota terpakai per undangan = semua recipient yang dibuat (queued/sent/
-- delivered/failed). Skipped (opt-out / tanpa nomor) TIDAK dibuat sebagai
-- recipient sehingga tidak memakan kuota — provider tidak pernah ditagih
-- untuk mereka.
SELECT count(*) FROM wa_blast_recipients r
JOIN wa_blasts b ON b.id = r.blast_id
WHERE b.invitation_id = $1 AND r.status IN ('queued', 'sent', 'delivered', 'failed');

-- name: MarkRecipientSent :execrows
UPDATE wa_blast_recipients
SET status = 'sent', provider_msg_id = $2, sent_at = now(), attempts = attempts + 1
WHERE id = $1;

-- name: MarkRecipientFailed :execrows
UPDATE wa_blast_recipients
SET status = 'failed', error = $2, attempts = attempts + 1
WHERE id = $1;

-- name: MarkRecipientOptedOut :execrows
UPDATE wa_blast_recipients
SET status = 'opted_out', error = $2
WHERE id = $1;

-- name: IncrementRecipientAttempts :execrows
-- Naikkan percobaan kirim tanpa mengubah status (dipakai saat provider
-- gagal sementara dan job akan di-retry River).
UPDATE wa_blast_recipients
SET attempts = attempts + 1
WHERE id = $1;

-- ---------- Circuit breaker (biaya) ----------

-- name: CountSentTodayByOwner :one
SELECT count(*) FROM wa_blast_recipients r
JOIN wa_blasts b ON b.id = r.blast_id
WHERE b.owner_id = $1 AND r.status IN ('sent', 'delivered') AND r.sent_at >= date_trunc('day', now());

-- name: CountSentTodayGlobal :one
SELECT count(*) FROM wa_blast_recipients
WHERE status IN ('sent', 'delivered') AND sent_at >= date_trunc('day', now());

-- name: SumQuotasByOwner :one
-- Jumlah kuota blast semua undangan milik owner (dipakai sebagai batas
-- harian per tenant bila env override tidak diisi).
SELECT COALESCE(SUM((p.limits ->> 'wa_blast_quota')::int), 0)::bigint
FROM packages p
JOIN invitations i ON i.package_id = p.id
WHERE i.owner_id = $1;

-- ---------- Opt-out (STOP) ----------

-- name: InsertOptOut :one
-- Idempoten: nomor yang sudah opt-out tetap opt-out (alasan diperbarui).
INSERT INTO wa_opt_outs (phone_e164, reason) VALUES ($1, $2)
ON CONFLICT (phone_e164) DO UPDATE SET reason = EXCLUDED.reason
RETURNING *;

-- name: IsOptedOut :one
SELECT EXISTS (SELECT 1 FROM wa_opt_outs WHERE phone_e164 = $1);

-- name: ListOptOuts :many
SELECT * FROM wa_opt_outs ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- ---------- Suspensi tenant ----------

-- name: GetUserWASuspended :one
SELECT wa_suspended_at FROM users WHERE id = $1;

-- name: SetUserWASuspended :execrows
-- Hanya bila belum tersuspensi (idempoten; kembalikan 1 bila baru diset).
UPDATE users SET wa_suspended_at = now()
WHERE id = $1 AND wa_suspended_at IS NULL;
