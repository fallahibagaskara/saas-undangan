// Klien API — fetch dengan credentials:'include' agar cookie sesi
// `__Host-` (HttpOnly, host-only) mengalir. TIDAK ADA token di localStorage:
// dashboard tidak pernah melihat token sesi.
//
// Keamanan klien:
// - Semua request JSON mengirim Content-Type: application/json (syarat
//   pemeriksaan mutasi server) dan Origin otomatis dari browser.
// - Pesan error ditampilkan apa adanya dari server (server sudah generik
//   untuk login/register — tidak membocorkan keberadaan akun).

import type {
	AdminAuditRow,
	AdminStats,
	AdminUserDetail,
	AdminUserRow,
	BlastDTO,
	BlastDetail,
	CheckinListDTO,
	CheckinResultDTO,
	CreateOrderOutput,
	CreatedGuest,
	GiftRegistryItemDTO,
	GiftRegistryItemInput,
	GuestDTO,
	GuestImportResult,
	InvitationData,
	InvitationVariantDTO,
	InvitationDTO,
	InvitationVersion,
	MediaConfirmOutput,
	MediaReserveOutput,
	OrderActionDTO,
	OrderActionKind,
	OrderDTO,
	PackageDTO,
	PreviewOutput,
	PublishResult,
	QRTokenDTO,
	RSVPDTO,
	SectionDTO,
	TotpSetupOutput,
	TotpStatus,
	ThemeDTO,
	TotpVerifySetupOutput,
	UserDTO,
	UsherLoginDTO,
	UsherPINCreatedDTO,
	UsherPINStatusDTO,
	VariantDataOverride,
	WishDTO
} from './types';

export class ApiError extends Error {
	status: number;
	constructor(status: number, message: string) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
	}
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
	const res = await fetch(path, {
		...init,
		credentials: 'include',
		headers: { 'Content-Type': 'application/json', ...(init.headers ?? {}) }
	});
	const body = await res.json().catch(() => null);
	if (!res.ok) {
		const detail =
			body && typeof body.detail === 'string' && body.detail.length > 0
				? body.detail
				: `Terjadi kesalahan (HTTP ${res.status}). Coba lagi.`;
		throw new ApiError(res.status, detail);
	}
	return body as T;
}

const post = <T>(path: string, data: unknown): Promise<T> =>
	request<T>(path, { method: 'POST', body: JSON.stringify(data) });

// ---- Auth ----
export const api = {
	me: () => request<UserDTO>('/v1/me'),
	login: (email: string, password: string) =>
		post<{ ok: boolean }>('/v1/auth/login', { email, password }),
	// turnstile_token: token widget Turnstile sekali pakai (backlog
	// B-2); kosong hanya di dev lokal tanpa site key.
	register: (email: string, password: string, display_name: string, turnstile_token = '') =>
		post<{ ok: boolean }>('/v1/auth/register', {
			email,
			password,
			display_name,
			...(turnstile_token ? { turnstile_token } : {})
		}),
	requestOtp: (phone: string, purpose: 'login' | 'register', turnstile_token = '') =>
		post<{ ok: boolean }>('/v1/auth/otp/request', {
			phone,
			purpose,
			...(turnstile_token ? { turnstile_token } : {})
		}),
	verifyOtp: (phone: string, purpose: 'login' | 'register', code: string) =>
		post<{ ok: boolean }>('/v1/auth/otp/verify', { phone, purpose, code }),
	logout: () => post<{ ok: boolean }>('/v1/auth/logout', {}),
	resendVerification: (email: string) =>
		post<{ ok: boolean }>('/v1/auth/email/resend', { email }),
	verifyEmail: (token: string) => post<{ ok: boolean }>('/v1/auth/email/verify', { token }),
	requestPasswordReset: (email: string) =>
		post<{ ok: boolean }>('/v1/auth/password/reset/request', { email }),
	confirmPasswordReset: (token: string, new_password: string) =>
		post<{ ok: boolean }>('/v1/auth/password/reset/confirm', { token, new_password }),
	changePassword: (current_password: string, new_password: string) =>
		post<{ ok: boolean }>('/v1/auth/password/change', { current_password, new_password }),

	// ---- Paket & order ----
	listPackages: () => request<{ packages: PackageDTO[] }>('/v1/packages'),
	listThemes: () => request<{ items: ThemeDTO[] }>('/v1/themes'),
	listOrders: () => request<{ orders: OrderDTO[]; total: number }>('/v1/orders'),
	getOrder: (id: string) => request<OrderDTO>(`/v1/orders/${encodeURIComponent(id)}`),
	createOrder: (package_code: string, receipt_email?: string) =>
		post<CreateOrderOutput>('/v1/orders', {
			package_code,
			...(receipt_email ? { receipt_email } : {})
		}),

	// ---- Undangan ----
	listInvitations: () =>
		request<{ items: InvitationDTO[]; total: number }>('/v1/invitations'),
	getInvitation: (id: string) => request<InvitationDTO>(`/v1/invitations/${encodeURIComponent(id)}`),
	createInvitation: (order_id: string, slug?: string, title?: string, mode?: 'kosong') =>
		post<InvitationDTO>('/v1/invitations', {
			order_id,
			...(slug ? { slug } : {}),
			...(title ? { title } : {}),
			// mode "kosong" (Fase B §4.4): undangan lahir dengan 1 section
			// cover saja; tanpa mode = susunan template bawaan.
			...(mode ? { mode } : {})
		}),
	// Meta undangan: PATCH partial bila server sudah menyediakannya (QA-RND-01);
	// bila endpoint PATCH belum terdaftar (404/405), jatuh ke PUT full yang
	// mewajibkan title + slug bersama. PUT full tetap jalan selama PATCH
	// belum rilis — editor tidak memblokir sprint menunggu PATCH.
	updateInvitationMeta: async (id: string, title: string, slug: string) => {
		const path = `/v1/invitations/${encodeURIComponent(id)}`;
		try {
			return await request<InvitationDTO>(path, {
				method: 'PATCH',
				body: JSON.stringify({ title, slug })
			});
		} catch (err) {
			if (err instanceof ApiError && (err.status === 404 || err.status === 405)) {
				return request<InvitationDTO>(path, {
					method: 'PUT',
					body: JSON.stringify({ title, slug })
				});
			}
			throw err;
		}
	},
	getInvitationData: (id: string) =>
		request<InvitationData>(`/v1/invitations/${encodeURIComponent(id)}/data`),
	updateInvitationData: (id: string, data: InvitationData) =>
		request<InvitationData>(`/v1/invitations/${encodeURIComponent(id)}/data`, {
			method: 'PUT',
			body: JSON.stringify(data)
		}),
	getSections: (id: string) =>
		request<{ items: SectionDTO[] }>(`/v1/invitations/${encodeURIComponent(id)}/sections`),
	updateSections: (id: string, sections: { type: string; variant: string; enabled: boolean; config: Record<string, unknown> }[]) =>
		request<{ items: SectionDTO[] }>(`/v1/invitations/${encodeURIComponent(id)}/sections`, {
			method: 'PUT',
			body: JSON.stringify({ sections })
		}),
	// ---- Split Invitation: varian segmen (migrasi 00017) ----
	listVariants: (id: string) =>
		request<{ items: InvitationVariantDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/variants`
		),
	createVariant: (id: string, key: string, name: string) =>
		post<InvitationVariantDTO>(`/v1/invitations/${encodeURIComponent(id)}/variants`, { key, name }),
	deleteVariant: (id: string, variantId: string) =>
		request<{ deleted: boolean }>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}`,
			{ method: 'DELETE' }
		),
	getVariantSections: (id: string, variantId: string) =>
		request<{ items: SectionDTO[] }>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}/sections`
		),
	updateVariantSections: (
		id: string,
		variantId: string,
		sections: { type: string; variant: string; enabled: boolean; config: Record<string, unknown> }[]
	) =>
		request<{ items: SectionDTO[] }>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}/sections`,
			{ method: 'PUT', body: JSON.stringify({ sections }) }
		),
	previewVariant: (id: string, variantId: string) =>
		post<PreviewOutput>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}/preview`,
			{}
		),
	getVariantData: (id: string, variantId: string) =>
		request<VariantDataOverride>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}/data`
		),
	updateVariantData: (id: string, variantId: string, data: VariantDataOverride) =>
		request<VariantDataOverride>(
			`/v1/invitations/${encodeURIComponent(id)}/variants/${encodeURIComponent(variantId)}/data`,
			{ method: 'PUT', body: JSON.stringify(data) }
		),
	assignGuestVariant: (id: string, guestId: string, variantId: string | null) =>
		post<{ guest_id: string; variant_id?: string }>(
			`/v1/invitations/${encodeURIComponent(id)}/guests/${encodeURIComponent(guestId)}/variant`,
			{ variant_id: variantId }
		),
	publishInvitation: (id: string) =>
		post<PublishResult>(`/v1/invitations/${encodeURIComponent(id)}/publish`, {}),
	suspendInvitation: (id: string) =>
		post<InvitationDTO>(`/v1/invitations/${encodeURIComponent(id)}/suspend`, {}),
	unpublishInvitation: (id: string) =>
		post<InvitationDTO>(`/v1/invitations/${encodeURIComponent(id)}/unpublish`, {}),
	resumeInvitation: (id: string) =>
		post<InvitationDTO>(`/v1/invitations/${encodeURIComponent(id)}/resume`, {}),
	previewInvitation: (id: string) =>
		post<PreviewOutput>(`/v1/invitations/${encodeURIComponent(id)}/preview`, {}),
	listVersions: (id: string) =>
		request<{ items: InvitationVersion[] }>(
			`/v1/invitations/${encodeURIComponent(id)}/versions`
		),
	rollbackVersion: (id: string, version: number) =>
		post<PublishResult>(
			`/v1/invitations/${encodeURIComponent(id)}/versions/${version}/rollback`,
			{}
		),

	// ---- Tamu / RSVP / ucapan (owner) ----
	createGuest: (id: string, name: string, phone?: string, group?: string) =>
		post<CreatedGuest>(`/v1/invitations/${encodeURIComponent(id)}/guests`, {
			name,
			...(phone ? { phone } : {}),
			...(group ? { group } : {})
		}),
	listGuests: (id: string) =>
		request<{ items: GuestDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/guests`
		),
	listRSVPs: (id: string) =>
		request<{ items: RSVPDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/rsvps`
		),
	listWishes: (id: string) =>
		request<{ items: WishDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/wishes`
		),
	moderateWish: (id: string, wishId: string, visible: boolean) =>
		post<{ id: string; is_hidden: boolean }>(
			`/v1/invitations/${encodeURIComponent(id)}/wishes/${encodeURIComponent(wishId)}/moderate`,
			{ visible }
		),
	importGuests: (id: string, content: string, filename?: string) =>
		post<GuestImportResult>(`/v1/invitations/${encodeURIComponent(id)}/guests/import`, {
			content,
			...(filename ? { filename } : {})
		}),

	// ---- Gift Registry (owner) ----
	listGiftRegistry: (id: string) =>
		request<{ items: GiftRegistryItemDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/gift-registry`
		),
	createGiftRegistryItem: (id: string, input: GiftRegistryItemInput) =>
		post<GiftRegistryItemDTO>(
			`/v1/invitations/${encodeURIComponent(id)}/gift-registry`,
			input
		),
	updateGiftRegistryItem: (id: string, itemId: string, input: GiftRegistryItemInput) =>
		request<GiftRegistryItemDTO>(
			`/v1/invitations/${encodeURIComponent(id)}/gift-registry/${encodeURIComponent(itemId)}`,
			{ method: 'PUT', body: JSON.stringify(input) }
		),
	deleteGiftRegistryItem: (id: string, itemId: string) =>
		request<{ ok: boolean }>(
			`/v1/invitations/${encodeURIComponent(id)}/gift-registry/${encodeURIComponent(itemId)}`,
			{ method: 'DELETE' }
		),

	// ---- Media ----
	reserveMedia: (invitation_id: string, content_type: string, size_bytes: number) =>
		post<MediaReserveOutput>('/v1/media', { invitation_id, content_type, size_bytes }),
	confirmMedia: (asset_id: string) =>
		post<MediaConfirmOutput>(`/v1/media/${encodeURIComponent(asset_id)}/confirm`, {}),

	// ---- Tamu: ambil-ulang tautan (QA-EDT-04) ----
	reissueGuest: (id: string, guestId: string) =>
		post<CreatedGuest>(
			`/v1/invitations/${encodeURIComponent(id)}/guests/${encodeURIComponent(guestId)}/reissue`,
			{}
		),

	// ---- WA Blast ----
	createBlast: (
		id: string,
		category: string,
		language: string,
		guest_ids?: string[]
	) =>
		post<BlastDetail>(`/v1/invitations/${encodeURIComponent(id)}/blast`, {
			category,
			language,
			...(guest_ids && guest_ids.length > 0 ? { guest_ids } : {})
		}),
	listBlasts: (id: string, limit = 100) =>
		request<{ items: BlastDTO[]; total: number }>(
			`/v1/invitations/${encodeURIComponent(id)}/blasts?limit=${limit}`
		),
	getBlast: (id: string, blastId: string) =>
		request<BlastDetail>(
			`/v1/invitations/${encodeURIComponent(id)}/blasts/${encodeURIComponent(blastId)}`
		),
	optOutWA: (phone: string, reason?: string) =>
		post<{ phone: string; opted_out: boolean }>('/v1/wa/opt-out', {
			phone,
			...(reason ? { reason } : {})
		}),

	// ---- 2FA TOTP (admin/support) ----
	totpStatus: () => request<TotpStatus>('/v1/auth/totp/status'),
	totpSetup: () => post<TotpSetupOutput>('/v1/auth/totp/setup', {}),
	totpVerifySetup: (code: string) =>
		post<TotpVerifySetupOutput>('/v1/auth/totp/verify-setup', { code }),
	totpVerify: (code: string) => post<UserDTO>('/v1/auth/totp/verify', { code }),
	totpDisable: (password: string) =>
		post<{ ok: boolean }>('/v1/auth/totp/disable', { password }),

	// ---- Panel Admin minimal ----
	adminStats: () => request<AdminStats>('/v1/admin/stats'),
	adminListUsers: (q = '', limit = 20, offset = 0) =>
		request<{ items: AdminUserRow[]; total: number }>(
			`/v1/admin/users?q=${encodeURIComponent(q)}&limit=${limit}&offset=${offset}`
		),
	adminGetUser: (id: string) =>
		request<AdminUserDetail>(`/v1/admin/users/${encodeURIComponent(id)}`),
	adminUnsuspendWA: (id: string) =>
		post<{ ok: boolean }>(`/v1/admin/users/${encodeURIComponent(id)}/wa-unsuspend`, {}),
	adminListAuditLogs: (action = '', actor = '', limit = 20, offset = 0) =>
		request<{ items: AdminAuditRow[]; total: number }>(
			`/v1/admin/audit-logs?action=${encodeURIComponent(action)}&actor=${encodeURIComponent(actor)}&limit=${limit}&offset=${offset}`
		),
	adminListOrderActions: (status = '', limit = 20, offset = 0) =>
		request<{ items: OrderActionDTO[]; total: number }>(
			`/v1/admin/order-actions?status=${encodeURIComponent(status)}&limit=${limit}&offset=${offset}`
		),
	adminRequestOrderAction: (orderId: string, kind: OrderActionKind, reason: string) =>
		post<OrderActionDTO>(`/v1/admin/orders/${encodeURIComponent(orderId)}/request-action`, {
			kind,
			reason
		}),
	adminDecideOrderAction: (id: string, approve: boolean, note?: string) =>
		post<OrderActionDTO>(`/v1/admin/order-actions/${encodeURIComponent(id)}/decide`, {
			approve,
			...(note ? { note } : {})
		}),

	// ---- QR Check-in ----
	generateGuestQR: (id: string, guestId: string) =>
		post<QRTokenDTO>(
			`/v1/invitations/${encodeURIComponent(id)}/guests/${encodeURIComponent(guestId)}/qr`,
			{}
		),
	getGuestQR: (id: string, guestId: string) =>
		request<QRTokenDTO>(
			`/v1/invitations/${encodeURIComponent(id)}/guests/${encodeURIComponent(guestId)}/qr`
		),
	checkinGuest: (id: string, qr_token: string) =>
		post<CheckinResultDTO>(`/v1/invitations/${encodeURIComponent(id)}/checkin`, { qr_token }),
	listCheckins: (id: string) =>
		request<CheckinListDTO>(`/v1/invitations/${encodeURIComponent(id)}/checkins`),

	// ---- PIN usher (owner kelola; usher login tanpa akun) ----
	getUsherPIN: (id: string) =>
		request<UsherPINStatusDTO>(`/v1/invitations/${encodeURIComponent(id)}/usher-pin`),
	createUsherPIN: (id: string) =>
		post<UsherPINCreatedDTO>(`/v1/invitations/${encodeURIComponent(id)}/usher-pin`, {}),
	disableUsherPIN: (id: string) =>
		request<UsherPINStatusDTO>(`/v1/invitations/${encodeURIComponent(id)}/usher-pin`, {
			method: 'DELETE'
		}),
	// Sesi usher adalah Bearer token terbatas (12 jam, satu undangan),
	// BUKAN cookie sesi owner — halaman /usher menyimpannya di
	// sessionStorage (mati saat tab ditutup), tidak pernah localStorage.
	usherLogin: (slug: string, pin: string) =>
		post<UsherLoginDTO>('/v1/usher/login', { slug, pin }),
	usherMe: (token: string) =>
		request<UsherLoginDTO>('/v1/usher/me', {
			headers: { Authorization: `Bearer ${token}` }
		}),
	usherCheckin: (token: string, qr_token: string) =>
		request<CheckinResultDTO>('/v1/usher/checkin', {
			method: 'POST',
			headers: { Authorization: `Bearer ${token}` },
			body: JSON.stringify({ qr_token })
		}),
	usherCheckins: (token: string) =>
		request<CheckinListDTO>('/v1/usher/checkins', {
			headers: { Authorization: `Bearer ${token}` }
		}),
	usherLogout: (token: string) =>
		request<{ ok: boolean }>('/v1/usher/logout', {
			method: 'POST',
			headers: { Authorization: `Bearer ${token}` },
			body: JSON.stringify({})
		})
};
