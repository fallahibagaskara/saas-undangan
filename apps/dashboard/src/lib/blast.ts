// WA Blast — katalog template & estimasi penerima (sisi klien).
//
// ISI TEMPLATE DI SINI ADALAH SALINAN `services/api/internal/wa/templates.go`
// (sumber kebenaran ada di server — nama template yang diajukan ke Meta dan
// isi pesannya ditentukan server; dashboard hanya memakai salinan ini untuk
// PRATINJAU sebelum kirim). Bila template server berubah, samakan file ini.
// Pratinjau TIDAK dikirim ke provider dan tidak dicatat di log.
//
// Estimasi penerima meniru aturan server (internal/blast/service.go):
// nomor harus E.164 (`^\+[1-9][0-9]{7,14}$`), nomor duplikat dihitung sekali.
// Opt-out TIDAK bisa diketahui klien (tidak ada endpoint daftar opt-out) —
// estimasi dilabeli "sebelum pemeriksaan opt-out" dan angka final selalu
// dari respons server setelah blast dibuat.

import type { BlastCategory, GuestDTO, RSVPDTO } from './types';

export interface BlastCategoryMeta {
	id: BlastCategory;
	label: string;
	templateName: string;
	bodyId: string;
	bodyEn: string;
}

export const BLAST_CATEGORIES: BlastCategoryMeta[] = [
	{
		id: 'invitation',
		label: 'Kirim Undangan',
		templateName: 'undangan_invitation',
		bodyId:
			'Halo {{nama}}, {{mempelai}} mengundangmu ke pernikahan kami pada {{tanggal}}. Lihat undangan dan konfirmasi kehadiran di sini: {{link}}',
		bodyEn:
			'Hi {{nama}}, {{mempelai}} invite you to our wedding on {{tanggal}}. View the invitation and confirm your attendance here: {{link}}'
	},
	{
		id: 'rsvp_reminder',
		label: 'Pengingat RSVP',
		templateName: 'undangan_rsvp_reminder',
		bodyId:
			'Halo {{nama}}, pengingat dari {{mempelai}} — mohon konfirmasi kehadiranmu untuk {{tanggal}} di sini: {{link}}',
		bodyEn:
			'Hi {{nama}}, a friendly reminder from {{mempelai}} — please confirm your attendance for {{tanggal}} here: {{link}}'
	},
	{
		id: 'event_reminder',
		label: 'Pengingat Acara',
		templateName: 'undangan_event_reminder',
		bodyId:
			'Halo {{nama}}, acara {{mempelai}} tinggal sebentar lagi — {{tanggal}}. Detail dan lokasi: {{link}}',
		bodyEn:
			"Hi {{nama}}, {{mempelai}}'s event is coming up soon — {{tanggal}}. Details and location: {{link}}"
	},
	{
		id: 'qr_code',
		label: 'Kirim Kode QR',
		templateName: 'undangan_qr_code',
		bodyId:
			'Halo {{nama}}, ini kode QR check-in kamu untuk acara {{mempelai}} pada {{tanggal}}. Tunjukkan tautan ini di pintu masuk: {{link}}',
		bodyEn:
			'Hi {{nama}}, here is your check-in QR code for {{mempelai}}\'s event on {{tanggal}}. Show this link at the entrance: {{link}}'
	}
];

export function categoryMeta(id: BlastCategory): BlastCategoryMeta {
	return BLAST_CATEGORIES.find((c) => c.id === id) ?? BLAST_CATEGORIES[0];
}

export const BLAST_STATUS_LABEL: Record<string, string> = {
	queued: 'Antre',
	processing: 'Diproses',
	done: 'Selesai',
	failed: 'Gagal',
	partially_failed: 'Sebagian gagal'
};

export function blastStatusLabel(status: string): string {
	return BLAST_STATUS_LABEL[status] ?? status;
}

// Nomor E.164 yang diterima server: ^\+[1-9][0-9]{7,14}$
const PHONE_E164_RE = /^\+[1-9][0-9]{7,14}$/;
export function isValidBlastPhone(phone: string | undefined | null): boolean {
	return !!phone && PHONE_E164_RE.test(phone.trim());
}

// Normalisasi nama untuk pencocokan RSVP — RSVP disimpan per nama
// ternormalisasi di server (huruf kecil, spasi dirapikan). Cocokkan dengan
// cara yang sama; bila ragu, tamu dianggap belum RSVP (lebih aman: blast
// terkirim ke orang yang mungkin sudah RSVP daripada sebaliknya).
export function normalizeName(name: string): string {
	return name.toLowerCase().replace(/\s+/g, ' ').trim();
}

export type BlastSegment = 'all' | 'no_rsvp' | 'not_checked_in';

export const BLAST_SEGMENTS: { id: BlastSegment; label: string; hint: string }[] = [
	{ id: 'all', label: 'Semua tamu', hint: 'Seluruh daftar tamu undangan ini.' },
	{
		id: 'no_rsvp',
		label: 'Belum RSVP',
		hint: 'Tamu yang namanya belum tercatat di RSVP (dicocokkan dari nama).'
	},
	{
		id: 'not_checked_in',
		label: 'Belum check-in',
		hint: 'Tamu yang belum tercatat hadir di daftar check-in.'
	}
];

export interface BlastEstimate {
	/** Tamu segmen ini (sebelum filter nomor). */
	segmentGuests: number;
	/** Tamu segmen ini yang punya nomor E.164 valid & tidak duplikat. */
	eligible: number;
	/** Tamu segmen ini tanpa nomor / nomor tidak valid. */
	withoutPhone: number;
	/** Nomor duplikat di segmen ini (dihitung sekali). */
	duplicates: number;
	/** ID tamu yang layak — dikirim sebagai guest_ids (kosong = semua tamu). */
	eligibleGuestIds: string[];
}

// Hitung perkiraan penerima untuk satu segmen. Opt-out tidak bisa diperiksa
// dari klien — hasil ini selalu "sebelum pemeriksaan opt-out".
export function estimateBlastRecipients(
	guests: GuestDTO[],
	rsvps: RSVPDTO[],
	checkedInIds: Set<string>,
	segment: BlastSegment
): BlastEstimate {
	let segmentGuests = guests;
	if (segment === 'no_rsvp') {
		const rsvpNames = new Set(rsvps.map((r) => normalizeName(r.name)));
		segmentGuests = guests.filter((g) => !rsvpNames.has(normalizeName(g.name)));
	} else if (segment === 'not_checked_in') {
		segmentGuests = guests.filter((g) => !checkedInIds.has(g.id));
	}
	const seen = new Set<string>();
	let eligible = 0;
	let withoutPhone = 0;
	let duplicates = 0;
	const eligibleGuestIds: string[] = [];
	for (const g of segmentGuests) {
		if (!isValidBlastPhone(g.phone)) {
			withoutPhone++;
			continue;
		}
		const phone = g.phone!.trim();
		if (seen.has(phone)) {
			duplicates++;
			continue;
		}
		seen.add(phone);
		eligible++;
		eligibleGuestIds.push(g.id);
	}
	return {
		segmentGuests: segmentGuests.length,
		eligible,
		withoutPhone,
		duplicates,
		eligibleGuestIds
	};
}

export interface TemplateVars {
	guestName: string;
	coupleName: string;
	eventDate: string;
	inviteLink: string;
}

// Render pratinjau isi template dengan variabel contoh.
export function renderTemplatePreview(
	category: BlastCategory,
	language: 'id' | 'en',
	vars: TemplateVars
): string {
	const meta = categoryMeta(category);
	const body = language === 'en' ? meta.bodyEn : meta.bodyId;
	return body
		.replaceAll('{{nama}}', vars.guestName)
		.replaceAll('{{mempelai}}', vars.coupleName)
		.replaceAll('{{tanggal}}', vars.eventDate)
		.replaceAll('{{link}}', vars.inviteLink);
}
