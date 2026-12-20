// Tipe DTO mengikuti OpenAPI server (services/api, /openapi.json).
// Klien ini ditulis tangan dari kontrak huma; bila kontrak berubah, samakan
// dengan /openapi.json (rencana: generate via openapi-typescript — lihat README).

export interface UserDTO {
	id: string;
	display_name: string;
	email?: string | null;
	phone?: string | null;
	role: string;
	// Status 2FA (hanya relevan untuk admin/support; /v1/me mengisi dua ini).
	totp_enabled?: boolean;
	totp_verified?: boolean;
}

// ---- Panel Admin minimal (sprint Admin) ----

export interface AdminUserRow {
	id: string;
	email?: string | null;
	phone?: string | null;
	display_name: string;
	role: string;
	status: string;
	wa_suspended_at?: string | null;
	created_at: string;
}

export interface AdminOrderSummary {
	id: string;
	public_code: string;
	amount_idr: number;
	status: string;
	paid_at?: string | null;
	created_at: string;
}

export interface AdminInvitationSummary {
	id: string;
	slug: string;
	status: string;
	title: string;
	current_version: number;
	created_at: string;
}

export interface AdminUserDetail {
	user: AdminUserRow;
	orders: AdminOrderSummary[];
	orders_total: number;
	invitations: AdminInvitationSummary[];
	invitations_total: number;
	blasts_total: number;
	blast_sent_total: number;
}

export interface AdminStats {
	users_total: number;
	paid_orders: number;
	published_invitations: number;
	blast_messages_sent: number;
	pending_order_actions: number;
}

export interface AdminAuditRow {
	id: number;
	actor_user_id?: string | null;
	action: string;
	target_type: string;
	target_id: string;
	ip?: string | null;
	metadata?: unknown;
	created_at: string;
}

export type OrderActionKind = 'refund' | 'manual_activate';
export type OrderActionStatus = 'pending' | 'executed' | 'rejected';

export interface OrderActionDTO {
	id: string;
	kind: OrderActionKind;
	order_id: string;
	requested_by: string;
	reason: string;
	status: OrderActionStatus;
	approved_by?: string | null;
	decided_at?: string | null;
	execution_note?: string | null;
	created_at: string;
	updated_at: string;
}

export interface TotpStatus {
	enabled: boolean;
	verified_this_session: boolean;
	recovery_codes_left: number;
}

export interface TotpSetupOutput {
	secret: string;
	otpauth_url: string;
	issuer: string;
	account: string;
}

export interface TotpVerifySetupOutput {
	ok: boolean;
	recovery_codes: string[];
	recovery_notice: string;
}

export interface PackageLimits {
	e_gift?: boolean;
	qr_checkin?: boolean;
	invitations?: number | null;
	active_months?: number | null;
	custom_domain?: boolean;
	dual_language?: boolean;
	gallery_assets?: number | null;
	gallery_videos?: number | null;
	video_assets?: number | null;
	wa_blast_quota?: number | null;
	support_priority?: boolean;
	live_stream_embed?: boolean;
	[key: string]: unknown;
}

export interface ThemeDTO {
	id: string;
	slug: string;
	name: string;
	category: string;
	tokens: unknown;
	is_premium: boolean;
	sort_order: number;
}

export interface PackageDTO {
	id: string;
	code: string;
	name: string;
	price_idr: number;
	strikethrough_price_idr?: number | null;
	limits: PackageLimits;
	sort_order: number;
}

export type OrderStatus =
	| 'draft'
	| 'pending_payment'
	| 'paid'
	| 'fulfilled'
	| 'expired'
	| 'cancelled'
	| 'refunded';

export interface OrderDTO {
	id: string;
	public_code: string;
	package_code: string;
	amount_idr: number;
	status: OrderStatus;
	created_at: string;
	expires_at?: string | null;
	paid_at?: string | null;
}

export interface CreateOrderOutput {
	order_id: string;
	public_code: string;
	package_code: string;
	amount_idr: number;
	status: OrderStatus;
	payment_url: string;
	expires_at: string;
}

// ---- Undangan (sprint Invitations + Editor) ----

export type InvitationStatus = 'draft' | 'published' | 'suspended' | 'expired';

export interface InvitationDTO {
	id: string;
	owner_id: string;
	package_id?: string;
	order_id?: string;
	slug: string;
	title: string;
	status: InvitationStatus;
	current_version: number;
	published_at?: string | null;
	expires_at?: string | null;
	created_at: string;
	updated_at: string;
}

export interface InvitationEvent {
	kind: 'akad' | 'resepsi' | 'ngunduh' | 'lainnya';
	date?: string;
	time?: string;
	venue: string;
	address?: string;
	mapsUrl?: string;
}

export interface InvitationAccount {
	bank: string;
	holder: string;
	number: string;
}

export interface InvitationData {
	brideName?: string;
	brideFullName?: string;
	brideParents?: string;
	groomName?: string;
	groomFullName?: string;
	groomParents?: string;
	quote?: string;
	quoteSource?: string;
	closingText?: string;
	themeSlug?: string;
	motionPreset?: 'hening' | 'lembut' | 'semarak';
	musicUrl?: string;
	events?: InvitationEvent[];
	accounts?: InvitationAccount[];
	en?: { quote?: string; closingText?: string };
	[key: string]: unknown;
}

export interface SectionDTO {
	id: string;
	type: string;
	variant: string;
	position: number;
	enabled: boolean;
	config: Record<string, unknown>;
}

export interface PublishResult {
	invitation: InvitationDTO;
	version: number;
	html_bytes: number;
	html_url: string;
	og_bytes: number;
	render_ms: number;
}

export interface InvitationVersion {
	version: number;
	created_at: string;
}

export interface GuestDTO {
	id: string;
	name: string;
	phone?: string;
	group?: string;
	/** Split Invitation: varian segmen tamu ini (absen = basis). */
	variant_id?: string;
	created_at: string;
}

/** Varian segmen undangan (Split Invitation, migrasi 00017). */
export interface InvitationVariantDTO {
	id: string;
	key: string;
	name: string;
	is_default: boolean;
	guest_count: number;
	created_at: string;
	updated_at: string;
	/** Timpaan data teks inti varian (migrasi 00018); {} = memakai basis. */
	data_override?: VariantDataOverride;
}

/**
 * Timpaan data teks inti per varian — subset teks InvitationData yang
 * boleh dibedakan per segmen. Field kosong/tidak ada = memakai basis.
 * Field struktural (events, accounts, tema, musik) tidak bisa ditimpa.
 */
export interface VariantDataOverride {
	brideName?: string;
	brideFullName?: string;
	brideParents?: string;
	groomName?: string;
	groomFullName?: string;
	groomParents?: string;
	quote?: string;
	quoteSource?: string;
	closingText?: string;
	en?: { quote?: string; closingText?: string };
}

export interface CreatedGuest {
	guest_id: string;
	name: string;
	token: string;
	invite_url: string;
}

export interface RSVPDTO {
	id: string;
	name: string;
	attendance: 'attending' | 'declined';
	guest_count: number;
	created_at: string;
}

export interface GiftRegistryItemDTO {
	id: string;
	name: string;
	estimated_price?: number;
	store_url?: string;
	note?: string;
	claimed: boolean;
	claim_name?: string;
	claimed_at?: string;
	created_at: string;
	updated_at: string;
}

export interface GiftRegistryItemInput {
	name: string;
	estimated_price?: number | null;
	store_url?: string;
	note?: string;
	clear_claim?: boolean;
}

export interface GuestImportFailure {
	row: number;
	name?: string;
	reason: string;
}

export interface GuestImportResult {
	total_rows: number;
	created: number;
	duplicates: GuestImportFailure[];
	failed: GuestImportFailure[];
}

export interface WishDTO {
	id: string;
	name: string;
	message: string;
	is_hidden: boolean;
	has_link: boolean;
	created_at: string;
}

export interface MediaReserveOutput {
	asset_id: string;
	storage_key: string;
	upload_url: string;
	upload_method: 'put' | 'multipart';
	upload_headers?: Record<string, string>;
	expires_at: string;
}

export interface MediaConfirmOutput {
	asset_id: string;
	storage_key: string;
	status: string;
	size_bytes: number;
	content_type: string;
}

export interface PreviewOutput {
	html: string;
	html_size: number;
}

// ---- WA Blast + QR Check-in (sprint Blast/QR) ----

export type BlastCategory = 'invitation' | 'rsvp_reminder' | 'event_reminder' | 'qr_code';
export type BlastStatus = 'queued' | 'processing' | 'done' | 'failed' | 'partially_failed';

export interface BlastRecipientDTO {
	id: string;
	guest_id?: string;
	phone_e164: string;
	status: string;
	provider_message_id?: string;
	error?: string;
	attempts: number;
	sent_at?: string;
	created_at: string;
}

export interface BlastDTO {
	id: string;
	invitation_id: string;
	template_name: string;
	category: BlastCategory;
	language: 'id' | 'en';
	status: BlastStatus;
	quota_reserved: number;
	total: number;
	sent_count: number;
	failed_count: number;
	skipped_count: number;
	created_at: string;
	completed_at?: string;
}

export interface BlastDetail {
	blast: BlastDTO;
	recipients: BlastRecipientDTO[];
}

export interface QRTokenDTO {
	guest_id: string;
	token?: string;
	payload?: string;
	issued: boolean;
}

export interface CheckinItemDTO {
	id: string;
	name: string;
	checked_in_at?: string;
}

export interface CheckinListDTO {
	items: CheckinItemDTO[];
	total_guests: number;
	checked_in: number;
}

export interface CheckinResultDTO {
	guest_id: string;
	name: string;
	checked_in_at: string;
	already_checked_in: boolean;
}

// ---- PIN usher QR check-in (gelombang 2, migrasi 00023) ----

export interface UsherPINStatusDTO {
	active: boolean;
	created_at?: string;
	updated_at?: string;
	locked_until?: string;
	active_sessions: number;
}

export interface UsherPINCreatedDTO {
	/** PIN mentah format XXXX-XXXX — hanya tampil sekali saat dibuat. */
	pin: string;
	status: UsherPINStatusDTO;
}

export interface UsherLoginDTO {
	/** Token sesi usher (Bearer) — kosong pada respons /v1/usher/me. */
	token?: string;
	expires_at: string;
	invitation_id: string;
	slug: string;
	title: string;
}
