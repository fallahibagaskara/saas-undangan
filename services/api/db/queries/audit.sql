-- Query audit log berantai hash (QA-03). Penulisan SELALU lewat paket
-- internal/audit dalam satu transaksi: kunci kepala rantai (FOR UPDATE) ->
-- INSERT polos -> perbarui kepala rantai.
-- INSERT polos TANPA RETURNING adalah keharusan: peran runtime hanya punya
-- grant INSERT pada audit_logs (append-only, QA-06).

-- name: GetAuditChainHead :one
SELECT last_entry_hash FROM audit_chain_head WHERE id = 1 FOR UPDATE;

-- name: InsertAuditLog :exec
INSERT INTO audit_logs (actor_user_id, action, target_type, target_id, ip, metadata, prev_hash, entry_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpdateAuditChainHead :exec
UPDATE audit_chain_head SET last_entry_hash = $1, updated_at = now() WHERE id = 1;
