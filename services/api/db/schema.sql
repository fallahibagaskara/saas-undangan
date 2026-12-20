-- FILE TERGENERATE oleh scripts/extract-schema.sh dari db/migrations/.
-- JANGAN EDIT MANUAL. Sumber kebenaran skema adalah file migrasi goose.

-- Ekstensi dasar. gen_random_uuid() dipakai sebagai default PK uuid di semua tabel.
CREATE EXTENSION IF NOT EXISTS pgcrypto;


-- Skema inti v2 (22 tabel). Uang selalu bigint rupiah. Waktu selalu timestamptz.
-- Konvensi tenant: tabel milik user membawa owner melalui invitations.owner_id
-- (atau owner_id langsung) dan dilindungi RLS di migrasi 00003.

-- ---------- Identitas & auth ----------

CREATE TABLE users (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email             text,
    email_verified_at timestamptz,
    phone_e164        text,
    phone_verified_at timestamptz,
    password_hash     text, -- argon2id PHC string; NULL untuk akun OTP-only
    display_name      text NOT NULL DEFAULT '',
    role              text NOT NULL DEFAULT 'customer'
                      CHECK (role IN ('customer', 'support', 'admin')),
    status            text NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'suspended')),
    totp_secret       text, -- 2FA admin/support (wajib sebelum launch, diisi sprint auth lanjutan)
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (email IS NOT NULL OR phone_e164 IS NOT NULL)
);
CREATE UNIQUE INDEX users_email_lower_uidx ON users (lower(email)) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX users_phone_uidx ON users (phone_e164) WHERE phone_e164 IS NOT NULL;

CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   text NOT NULL UNIQUE, -- SHA-256 hex dari token opaque; token mentah tidak pernah disimpan
    ip           inet,
    user_agent   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

CREATE TABLE otp_codes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_e164 text NOT NULL,
    purpose    text NOT NULL CHECK (purpose IN ('login', 'register', 'link', 'reauth')),
    code_hash  text NOT NULL, -- HMAC-SHA256(pepper, phone || ':' || code)
    attempts   int NOT NULL DEFAULT 0, -- percobaan gagal untuk kode ini
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX otp_codes_phone_idx ON otp_codes (phone_e164, created_at DESC);

-- Penghitung kegagalan KUMULATIF per nomor (syarat Rizky security-review-v2 §2):
-- menerbitkan kode baru TIDAK mereset jatah tebak; hanya verifikasi sukses yang mereset.
CREATE TABLE otp_phone_counters (
    phone_e164   text PRIMARY KEY,
    failed_total int NOT NULL DEFAULT 0,
    locked_until timestamptz,
    last_sent_at timestamptz,
    sent_window_started_at timestamptz,
    sent_in_window int NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- ---------- Katalog & transaksi ----------

CREATE TABLE packages (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code                    text NOT NULL UNIQUE, -- mis. 'tingkat-1'
    name                    text NOT NULL,
    price_idr               bigint NOT NULL CHECK (price_idr >= 0),
    strikethrough_price_idr bigint,
    limits                  jsonb NOT NULL DEFAULT '{}'::jsonb, -- kuota per paket = data, bukan kode
    is_active               boolean NOT NULL DEFAULT true,
    sort_order              int NOT NULL DEFAULT 0,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    public_code      text NOT NULL UNIQUE, -- = merchantOrderId Duitku (<= 50 char), dibuat server
    user_id          uuid NOT NULL REFERENCES users (id),
    package_id       uuid NOT NULL REFERENCES packages (id),
    package_snapshot jsonb NOT NULL, -- paket dibekukan saat order dibuat
    amount_idr       bigint NOT NULL CHECK (amount_idr >= 0),
    status           text NOT NULL DEFAULT 'draft'
                     CHECK (status IN ('draft', 'pending_payment', 'paid', 'fulfilled',
                                       'expired', 'cancelled', 'refunded')),
    invitation_id    uuid, -- diisi saat fulfillment; FK ditambahkan setelah tabel invitations ada di bawah
    expires_at       timestamptz,
    paid_at          timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);
CREATE INDEX orders_status_idx ON orders (status, created_at);

CREATE TABLE payments (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id      uuid NOT NULL REFERENCES orders (id),
    provider      text NOT NULL DEFAULT 'duitku',
    gateway_tx_id text, -- 'reference' dari Duitku
    method_code   text, -- kode metode Duitku (BC, M2, QRIS, ...)
    amount_idr    bigint NOT NULL,
    status        text NOT NULL DEFAULT 'initiated'
                  CHECK (status IN ('initiated', 'pending', 'success', 'failed', 'expired', 'refunded')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, gateway_tx_id)
);
CREATE INDEX payments_order_idx ON payments (order_id);

CREATE TABLE webhook_events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    gateway      text NOT NULL,
    event_key    text NOT NULL, -- mis. reference + ':' + resultCode
    payload      jsonb NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    UNIQUE (gateway, event_key)
);

-- ---------- Tema & template ----------

CREATE TABLE themes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       text NOT NULL UNIQUE,
    name       text NOT NULL,
    category   text NOT NULL DEFAULT 'modern',
    tokens     jsonb NOT NULL DEFAULT '{}'::jsonb, -- design token; divalidasi JSON Schema saat disimpan
    is_premium boolean NOT NULL DEFAULT false,
    is_active  boolean NOT NULL DEFAULT true,
    sort_order int NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE templates (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    theme_id           uuid NOT NULL REFERENCES themes (id),
    name               text NOT NULL,
    layout_variant     text NOT NULL DEFAULT 'default',
    sections_blueprint jsonb NOT NULL DEFAULT '[]'::jsonb,
    is_active          boolean NOT NULL DEFAULT true,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX templates_theme_idx ON templates (theme_id);

-- ---------- Undangan (tenant) ----------

CREATE TABLE invitations (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id        uuid NOT NULL REFERENCES users (id),
    package_id      uuid REFERENCES packages (id),
    order_id        uuid REFERENCES orders (id),
    slug            text NOT NULL UNIQUE, -- subdomain; divalidasi ^[a-z0-9-]{3,40}$ + daftar terlarang di aplikasi
    status          text NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft', 'published', 'suspended', 'expired')),
    title           text NOT NULL DEFAULT '',
    event_type      text NOT NULL DEFAULT 'wedding',
    current_version int NOT NULL DEFAULT 0,
    expires_at      timestamptz,
    published_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX invitations_owner_idx ON invitations (owner_id, created_at DESC);
ALTER TABLE orders ADD CONSTRAINT orders_invitation_fk
    FOREIGN KEY (invitation_id) REFERENCES invitations (id);

CREATE TABLE invitation_data (
    invitation_id uuid PRIMARY KEY REFERENCES invitations (id) ON DELETE CASCADE,
    data          jsonb NOT NULL DEFAULT '{}'::jsonb, -- mempelai, acara, amplop, string per-bahasa, dsb.
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invitation_sections (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    type          text NOT NULL, -- cover, couple, events, gallery, story, rsvp, wishes, gift, livestream, closing, ...
    variant       text NOT NULL DEFAULT 'default',
    position      int NOT NULL,
    is_enabled    boolean NOT NULL DEFAULT true,
    config        jsonb NOT NULL DEFAULT '{}'::jsonb, -- divalidasi JSON Schema (packages/schemas) sebelum disimpan
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, position)
);
CREATE INDEX invitation_sections_inv_idx ON invitation_sections (invitation_id, position);

CREATE TABLE invitation_versions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    version       int NOT NULL,
    snapshot      jsonb NOT NULL, -- data + sections + tema saat publish
    created_by    uuid REFERENCES users (id),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, version)
);

-- ---------- Tamu, RSVP, ucapan, amplop ----------

CREATE TABLE guests (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id   uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    name            text NOT NULL,
    normalized_name text NOT NULL, -- lower + trim + collapse spasi; kunci anti-duplikat
    phone_e164      text,
    group_label     text NOT NULL DEFAULT '',
    token_hash      text, -- SHA-256 hex token tamu >=128-bit; token mentah hanya ada di link
    checked_in_at   timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX guests_inv_norm_idx ON guests (invitation_id, normalized_name);
CREATE UNIQUE INDEX guests_token_uidx ON guests (token_hash) WHERE token_hash IS NOT NULL;

CREATE TABLE rsvps (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id   uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    guest_id        uuid REFERENCES guests (id) ON DELETE SET NULL,
    name            text NOT NULL,
    normalized_name text NOT NULL,
    attendance      text NOT NULL CHECK (attendance IN ('attending', 'declined')),
    guest_count     int NOT NULL DEFAULT 1 CHECK (guest_count >= 0 AND guest_count <= 20),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, normalized_name) -- satu entri per nama ternormalisasi per undangan
);

CREATE TABLE wishes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    guest_id      uuid REFERENCES guests (id) ON DELETE SET NULL,
    name          text NOT NULL,
    message       text NOT NULL,
    has_link      boolean NOT NULL DEFAULT false, -- ucapan bertautan: default tersembunyi (is_hidden) menunggu moderasi
    is_hidden     boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX wishes_inv_idx ON wishes (invitation_id, created_at DESC);

CREATE TABLE gifts (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id  uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    kind           text NOT NULL CHECK (kind IN ('bank', 'ewallet', 'qris', 'address')),
    provider_name  text NOT NULL DEFAULT '', -- BCA, OVO, ...
    account_name   text NOT NULL DEFAULT '',
    account_number text NOT NULL DEFAULT '',
    qr_asset_id    uuid, -- FK ke media_assets ditambahkan di bawah
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gifts_inv_idx ON gifts (invitation_id);

-- ---------- Media ----------

CREATE TABLE media_assets (
    id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id               uuid NOT NULL REFERENCES users (id),
    invitation_id          uuid REFERENCES invitations (id) ON DELETE SET NULL,
    storage_key            text NOT NULL UNIQUE, -- kunci objek R2 (acak dari server)
    kind                   text NOT NULL DEFAULT 'image' CHECK (kind IN ('image', 'video', 'audio')),
    content_type           text NOT NULL DEFAULT '',
    size_bytes             bigint NOT NULL DEFAULT 0,
    status                 text NOT NULL DEFAULT 'reserved'
                           CHECK (status IN ('reserved', 'validating', 'ready', 'orphaned', 'deleted')),
    reservation_expires_at timestamptz, -- reservasi kuota kedaluwarsa (syarat Rizky v2 §4)
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_assets_owner_idx ON media_assets (owner_id, status);
ALTER TABLE gifts ADD CONSTRAINT gifts_qr_asset_fk
    FOREIGN KEY (qr_asset_id) REFERENCES media_assets (id);

-- ---------- Domain ----------

CREATE TABLE domains (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    hostname      text NOT NULL UNIQUE,
    kind          text NOT NULL CHECK (kind IN ('subdomain', 'custom')),
    status        text NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'verified', 'active', 'detached')),
    cf_hostname_id text, -- id custom hostname di Cloudflare for SaaS
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX domains_inv_idx ON domains (invitation_id);

-- ---------- WA blast ----------

CREATE TABLE wa_blasts (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id  uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    owner_id       uuid NOT NULL REFERENCES users (id),
    template_name  text NOT NULL DEFAULT '',
    status         text NOT NULL DEFAULT 'queued'
                   CHECK (status IN ('queued', 'sending', 'done', 'failed', 'suspended')),
    quota_reserved int NOT NULL DEFAULT 0,
    sent_count     int NOT NULL DEFAULT 0,
    failed_count   int NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX wa_blasts_inv_idx ON wa_blasts (invitation_id, created_at DESC);

CREATE TABLE wa_blast_recipients (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    blast_id       uuid NOT NULL REFERENCES wa_blasts (id) ON DELETE CASCADE,
    guest_id       uuid REFERENCES guests (id) ON DELETE SET NULL,
    phone_e164     text NOT NULL,
    status         text NOT NULL DEFAULT 'queued'
                   CHECK (status IN ('queued', 'sent', 'delivered', 'failed', 'opted_out')),
    provider_msg_id text,
    error          text,
    sent_at        timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (blast_id, phone_e164)
);

-- ---------- Audit ----------

CREATE TABLE audit_logs (
    id          bigserial PRIMARY KEY,
    actor_user_id uuid REFERENCES users (id),
    action      text NOT NULL,
    target_type text NOT NULL DEFAULT '',
    target_id   text NOT NULL DEFAULT '',
    ip          inet,
    metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
    prev_hash   text, -- rantai hash append-only (diisi aplikasi)
    entry_hash  text,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_user_id, created_at DESC);
CREATE INDEX audit_logs_target_idx ON audit_logs (target_type, target_id, created_at DESC);


-- scripts/extract-schema.sh).

-- Token akun sekali pakai: verifikasi email (24 jam) & reset password (1 jam).
-- Token mentah TIDAK pernah disimpan — hanya SHA-256 hex (pola sesi).
CREATE TABLE account_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('email_verify', 'password_reset')),
    token_hash  text NOT NULL UNIQUE, -- SHA-256 hex dari token 256-bit
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_tokens_user_idx ON account_tokens (user_id, purpose, created_at DESC);

-- Penghitung kegagalan login PER AKUN (kunci: email ternormalisasi, berlaku
-- juga untuk email yang tidak terdaftar agar perilaku kunci tidak membocorkan
-- keberadaan akun). Melengkapi rate-limit per IP di middleware (PRD-v2 §5.2).
CREATE TABLE login_counters (
    email_lower  text PRIMARY KEY, -- lower(email) persis seperti dikirim klien
    failed_total int NOT NULL DEFAULT 0, -- kegagalan berurutan; sukses mereset
    locked_until timestamptz,
    last_failed_at timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Kepala rantai hash audit: satu baris (id=1). Penulis audit membaca baris ini
-- FOR UPDATE di dalam transaksi yang sama dengan INSERT audit_logs, sehingga
-- rantai tidak bercabang walau ada penulis bersamaan — tanpa perlu SELECT ke
-- audit_logs (yang memang tidak diberikan ke peran runtime, QA-06).
CREATE TABLE audit_chain_head (
    id              int PRIMARY KEY CHECK (id = 1),
    last_entry_hash text NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now()
);








ALTER TABLE wa_blasts
  ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT 'invitation'
    CHECK (category IN ('invitation', 'rsvp_reminder', 'event_reminder', 'qr_code')),
  ADD COLUMN IF NOT EXISTS language text NOT NULL DEFAULT 'id'
    CHECK (language IN ('id', 'en')),
  ADD COLUMN IF NOT EXISTS total int NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS skipped_count int NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS completed_at timestamptz;

ALTER TABLE wa_blast_recipients
  ADD COLUMN IF NOT EXISTS attempts int NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS wa_opt_outs (
    phone_e164 text PRIMARY KEY,
    reason     text NOT NULL DEFAULT 'stop',
    created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE users ADD COLUMN IF NOT EXISTS wa_suspended_at timestamptz;

ALTER TABLE guests ADD COLUMN IF NOT EXISTS qr_token_hash text;
CREATE UNIQUE INDEX IF NOT EXISTS guests_qr_token_uidx
    ON guests (qr_token_hash) WHERE qr_token_hash IS NOT NULL;

ALTER TABLE sessions ADD COLUMN twofa_at timestamptz;
ALTER TABLE users ADD COLUMN totp_verified_at timestamptz;

-- Kode pemulihan TOTP sekali pakai: hanya hash SHA-256 yang disimpan
-- (pola token sesi); kode mentah hanya tampil sekali saat dibuat.
CREATE TABLE admin_recovery_codes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  text NOT NULL UNIQUE,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_recovery_codes_user_idx ON admin_recovery_codes (user_id, used_at);

-- Aksi admin atas order yang butuh empat mata (refund / aktivasi manual).
-- status: pending -> executed (disetujui + dieksekusi atomik) atau rejected.
-- approved_by wajib berbeda dari requested_by (ditegakkan di lapisan layanan,
-- bukan CHECK — CHECK tidak bisa membandingkan dua kolom antar-baris user
-- dengan semantik "berbeda" yang butuh konteks sesi; lihat service admin).
CREATE TABLE admin_order_actions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind           text NOT NULL CHECK (kind IN ('refund', 'manual_activate')),
    order_id       uuid NOT NULL REFERENCES orders (id),
    requested_by   uuid NOT NULL REFERENCES users (id),
    reason         text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    status         text NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'executed', 'rejected')),
    approved_by    uuid REFERENCES users (id),
    decided_at     timestamptz,
    execution_note text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_order_actions_status_idx ON admin_order_actions (status, created_at DESC);
CREATE INDEX admin_order_actions_order_idx ON admin_order_actions (order_id, created_at DESC);
-- Paling banyak SATU pengajuan pending per order + jenis — pengajuan ganda
-- (dua admin mengajukan refund yang sama) ditolak di level DB.
CREATE UNIQUE INDEX admin_order_actions_pending_one_uidx
ON admin_order_actions (order_id, kind) WHERE status = 'pending';

CREATE TABLE gift_registry_items (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id   uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    name            text NOT NULL,
    estimated_price bigint, -- rupiah; NULL = harga tidak ditampilkan
    store_url       text NOT NULL DEFAULT '',
    note            text NOT NULL DEFAULT '',
    position        int NOT NULL DEFAULT 0,
    claim_name      text, -- nama tamu pengklaim; NULL = belum diklaim. HANYA untuk owner.
    claimed_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gift_registry_items_inv_idx ON gift_registry_items (invitation_id, position, created_at);


ALTER TABLE wa_blast_recipients ADD COLUMN IF NOT EXISTS link_token_enc text;

CREATE TABLE guest_link_tokens (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    guest_id      uuid NOT NULL REFERENCES guests (id) ON DELETE CASCADE,
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    blast_id      uuid REFERENCES wa_blasts (id) ON DELETE CASCADE,
    purpose       text NOT NULL DEFAULT 'blast' CHECK (purpose IN ('blast')),
    token_hash    text NOT NULL UNIQUE, -- SHA-256 hex; token mentah tidak pernah disimpan di tabel ini
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX guest_link_tokens_guest_idx ON guest_link_tokens (guest_id, created_at DESC);
CREATE INDEX guest_link_tokens_inv_idx ON guest_link_tokens (invitation_id, created_at DESC);

CREATE TABLE invitation_variants (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    key           text NOT NULL, -- kunci segmen: ^[a-z0-9-]{2,30}$ (divalidasi aplikasi)
    name          text NOT NULL, -- label tampil, mis. "Keluarga", "Teman Kantor"
    is_default    boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, key)
);
CREATE UNIQUE INDEX invitation_variants_one_default_uidx
    ON invitation_variants (invitation_id) WHERE is_default;
CREATE INDEX invitation_variants_inv_idx ON invitation_variants (invitation_id, created_at);

CREATE TABLE invitation_variant_sections (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    variant_id    uuid NOT NULL REFERENCES invitation_variants (id) ON DELETE CASCADE,
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    type          text NOT NULL,
    variant       text NOT NULL DEFAULT 'default',
    position      int NOT NULL,
    is_enabled    boolean NOT NULL DEFAULT true,
    config        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (variant_id, position)
);
CREATE INDEX invitation_variant_sections_var_idx ON invitation_variant_sections (variant_id, position);

ALTER TABLE guests ADD COLUMN IF NOT EXISTS variant_id uuid REFERENCES invitation_variants (id) ON DELETE SET NULL;
CREATE INDEX guests_variant_idx ON guests (variant_id) WHERE variant_id IS NOT NULL;

ALTER TABLE invitation_variants ADD COLUMN data_override jsonb NOT NULL DEFAULT '{}'::jsonb;




CREATE INDEX otp_codes_created_idx ON otp_codes (created_at);

CREATE TABLE usher_pins (
    invitation_id   uuid PRIMARY KEY REFERENCES invitations (id) ON DELETE CASCADE,
    pin_hash        text NOT NULL, -- argon2id PHC; PIN mentah tidak pernah disimpan
    version         int NOT NULL DEFAULT 1, -- naik tiap PIN diganti; sesi lama gugur
    failed_attempts int NOT NULL DEFAULT 0,
    locked_until    timestamptz, -- NULL = tidak terkunci
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE usher_sessions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    token_hash    text NOT NULL UNIQUE, -- SHA-256 hex token opaque; token mentah tidak disimpan
    pin_version   int NOT NULL, -- harus sama dengan usher_pins.version agar sesi sah
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usher_sessions_invitation_idx ON usher_sessions (invitation_id);
CREATE INDEX usher_sessions_expires_idx ON usher_sessions (expires_at);

