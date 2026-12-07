-- +goose Up
-- Ekstensi dasar. gen_random_uuid() dipakai sebagai default PK uuid di semua tabel.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- +goose Down
DROP EXTENSION IF EXISTS pgcrypto;
