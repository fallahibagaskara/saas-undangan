// Pustaka media editor.
// API belum punya endpoint daftar aset (GET /v1/invitations/{id}/media),
// jadi aset yang diunggah dari perangkat ini dicatat metadatanya di
// localStorage (BUKAN token/kredensial — hanya id + kunci storage + tipe).
// Aset yang dirujuk section tapi tidak ada di pustaka tetap bisa dipakai /
// dihapus — thumbnail-nya ditebak ekstensinya (png→jpg→webp→gif).
// Kuota final selalu ditegakkan server saat reservasi; angka di UI adalah
// hitungan dari perangkat ini (batas bawah) + aset yang dirujuk section.

import { api, ApiError } from './api';
import type { MediaConfirmOutput } from './types';

export type MediaKind = 'image' | 'video' | 'audio';

export interface LibraryAsset {
	asset_id: string;
	storage_key: string;
	content_type: string;
	size_bytes: number;
	kind: MediaKind;
	created_at: string;
}

const KEY_PREFIX = 'su-media-';

function key(invitationId: string): string {
	return KEY_PREFIX + invitationId;
}

export function loadLibrary(invitationId: string): LibraryAsset[] {
	try {
		const raw = localStorage.getItem(key(invitationId));
		if (!raw) return [];
		const parsed: unknown = JSON.parse(raw);
		return Array.isArray(parsed) ? (parsed as LibraryAsset[]) : [];
	} catch {
		return [];
	}
}

export function saveLibrary(invitationId: string, items: LibraryAsset[]): void {
	try {
		localStorage.setItem(key(invitationId), JSON.stringify(items));
	} catch {
		// localStorage penuh/dimatikan — pustaka sesi tetap jalan di memori.
	}
}

export function mediaUrl(storageKey: string): string {
	return '/media/' + storageKey;
}

export function kindOf(contentType: string): MediaKind {
	if (contentType.startsWith('video/')) return 'video';
	if (contentType.startsWith('audio/')) return 'audio';
	return 'image';
}

export const ACCEPTED_TYPES: Record<string, { label: string; maxBytes: number }> = {
	'image/png': { label: 'PNG', maxBytes: 10 * 1024 * 1024 },
	'image/jpeg': { label: 'JPEG', maxBytes: 10 * 1024 * 1024 },
	'image/webp': { label: 'WebP', maxBytes: 10 * 1024 * 1024 },
	'image/gif': { label: 'GIF', maxBytes: 10 * 1024 * 1024 },
	'video/mp4': { label: 'MP4', maxBytes: 100 * 1024 * 1024 },
	'video/webm': { label: 'WebM', maxBytes: 100 * 1024 * 1024 },
	'video/quicktime': { label: 'MOV', maxBytes: 100 * 1024 * 1024 },
	'audio/mpeg': { label: 'MP3', maxBytes: 10 * 1024 * 1024 }
};

export const ACCEPT_ATTR =
	'image/png,image/jpeg,image/webp,image/gif,video/mp4,video/webm,video/quicktime,audio/mpeg';

export function validateFile(file: File): string | null {
	if (file.type === 'image/svg+xml' || file.name.toLowerCase().endsWith('.svg')) {
		return 'SVG ditolak (risiko XSS) — pakai PNG, JPG, WebP, atau GIF.';
	}
	const spec = ACCEPTED_TYPES[file.type];
	if (!spec) {
		return `Tipe berkas "${file.type || file.name}" tidak diterima. Terima: PNG/JPG/WebP/GIF (maks 10 MB), MP4/WebM/MOV (maks 100 MB), MP3 (maks 10 MB).`;
	}
	if (file.size <= 0 || file.size > spec.maxBytes) {
		return `Ukuran ${formatBytes(file.size)} di luar batas ${spec.label} (maks ${formatBytes(spec.maxBytes)}).`;
	}
	return null;
}

export function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`;
	if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
	return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

export interface UploadProgress {
	phase: 'reserve' | 'upload' | 'confirm' | 'done';
	percent: number;
}

/** Unggah satu berkas: reservasi → upload (multipart lokal / PUT R2) → confirm. */
export async function uploadMedia(
	invitationId: string,
	file: File,
	onProgress?: (p: UploadProgress) => void
): Promise<MediaConfirmOutput> {
	onProgress?.({ phase: 'reserve', percent: 5 });
	const reserve = await api.reserveMedia(invitationId, file.type, file.size);
	if (reserve.upload_method === 'multipart') {
		// Driver local: POST multipart dengan XHR agar ada progres unggah.
		await new Promise<void>((resolve, reject) => {
			const xhr = new XMLHttpRequest();
			xhr.open('POST', reserve.upload_url, true);
			xhr.withCredentials = true;
			xhr.upload.onprogress = (e) => {
				if (e.lengthComputable) {
					onProgress?.({ phase: 'upload', percent: 10 + Math.round((e.loaded / e.total) * 75) });
				}
			};
			xhr.onload = () => {
				if (xhr.status >= 200 && xhr.status < 300) resolve();
				else {
					let msg = `Unggah gagal (HTTP ${xhr.status}).`;
					try {
						const body = JSON.parse(xhr.responseText) as { error?: string };
						if (body.error) msg = body.error;
					} catch {
						/* pakai pesan default */
					}
					reject(new ApiError(xhr.status, msg));
				}
			};
			xhr.onerror = () => reject(new ApiError(0, 'Unggah gagal — periksa koneksi.'));
			const form = new FormData();
			form.append('file', file, file.name);
			xhr.send(form);
		});
	} else {
		// R2: PUT langsung ke URL presigned.
		onProgress?.({ phase: 'upload', percent: 50 });
		const res = await fetch(reserve.upload_url, {
			method: 'PUT',
			body: file,
			headers: reserve.upload_headers ?? { 'Content-Type': file.type }
		});
		if (!res.ok) throw new ApiError(res.status, `Unggah ke penyimpanan gagal (HTTP ${res.status}).`);
	}
	onProgress?.({ phase: 'confirm', percent: 90 });
	const confirmed = await api.confirmMedia(reserve.asset_id);
	onProgress?.({ phase: 'done', percent: 100 });
	return confirmed;
}

/** Hitung pemakaian kuota dari pustaka + aset yang dirujuk section. */
export function countQuotaUsage(
	library: LibraryAsset[],
	sectionAssetIds: string[]
): { images: number; videos: number } {
	const seen = new Set<string>();
	let images = 0;
	let videos = 0;
	for (const a of library) {
		seen.add(a.asset_id);
		if (a.kind === 'image') images++;
		else if (a.kind === 'video') videos++;
	}
	// Aset yang dirujuk section tapi tidak ada di pustaka (unggah dari
	// perangkat lain): hitung sebagai gambar bila tidak diketahui — server
	// tetap menegakkan kuota final, ini hanya perkiraan UI.
	for (const id of sectionAssetIds) {
		if (!seen.has(id)) {
			seen.add(id);
			images++;
		}
	}
	return { images, videos };
}

/** Kumpulkan semua asset id yang dirujuk daftar section. */
export function collectSectionAssetIds(
	sections: { config: Record<string, unknown> }[]
): string[] {
	const ids = new Set<string>();
	const walk = (v: unknown) => {
		if (typeof v === 'string' && /^[0-9a-f]{8}-[0-9a-f-]{27,35}$/.test(v)) ids.add(v);
		else if (Array.isArray(v)) v.forEach(walk);
		else if (v && typeof v === 'object') Object.values(v).forEach(walk);
	};
	for (const s of sections) walk(s.config);
	return [...ids];
}
