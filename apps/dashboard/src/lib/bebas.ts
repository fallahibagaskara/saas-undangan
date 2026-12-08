// Block Bebas — Fase B evolusi editor (design/editor-evolution.md §4).
// Cerminan packages/schemas/section-bebas.schema.json: server adalah
// sumber kebenaran (geometri, kepemilikan aset, kuota ditegakkan di
// validateSectionList); konstanta & helper di sini hanya membangun
// editor bidang dan menjaga angka tetap di dalam bidang SEBELUM dikirim.
// Posisi selalu PERSEN relatif terhadap bidang (x/y/w), urutan array =
// layer (elemen terakhir paling atas). Stiker tidak punya w — lebar
// efektifnya berasal dari enum size (perkiraan pratinjau di editor;
// renderer server yang menentukan lebar akhirnya).

import { POSE_OPTIONS, type FieldOption } from './sections';

export const MAX_BAND_ELEMENTS = 12;
export const MAX_BANDS_PER_INVITATION = 6;

/** Batas geometri yang sama dengan validasi server (bebas.go). */
export const BAND_MAX_Y = 95;
export const BAND_MIN_W = 10;
export const BAND_MIN_W_TOMBOL = 30;

export type BebasKind = 'teks' | 'gambar' | 'stiker' | 'tombol' | 'pemisah';

export interface BebasElement {
	kind: BebasKind;
	x: number;
	y: number;
	w?: number;
	hidden?: boolean;
	// teks
	text?: string;
	size?: string;
	font?: string;
	align?: string;
	color?: string;
	bold?: boolean;
	// gambar
	assetId?: string;
	radius?: string;
	border?: string;
	// stiker (tepat satu dari set/pose)
	set?: string;
	pose?: string;
	// tombol
	label?: string;
	url?: string;
	style?: string;
}

export const RATIO_OPTIONS: FieldOption[] = [
	{ value: 'tinggi', label: 'Tinggi (4:5)' },
	{ value: 'potret', label: 'Potret (3:4)' },
	{ value: 'kotak', label: 'Kotak (1:1)' },
	{ value: 'lebar', label: 'Lebar (16:10)' }
];

/** Nilai CSS aspect-ratio per ratio bidang. */
export const RATIO_ASPECT: Record<string, string> = {
	tinggi: '4 / 5',
	potret: '3 / 4',
	kotak: '1 / 1',
	lebar: '16 / 10'
};

export const SURFACE_OPTIONS: FieldOption[] = [
	{ value: 'dasar', label: 'Dasar (ikuti tema)' },
	{ value: 'kartu', label: 'Kartu' },
	{ value: 'aksen-lembut', label: 'Aksen lembut' }
];

export const TEKS_SIZE_OPTIONS: FieldOption[] = [
	{ value: 'kecil', label: 'Kecil' },
	{ value: 'normal', label: 'Normal' },
	{ value: 'besar', label: 'Besar' },
	{ value: 'raksasa', label: 'Raksasa' }
];

export const TEKS_FONT_OPTIONS: FieldOption[] = [
	{ value: 'display', label: 'Huruf judul (display)' },
	{ value: 'body', label: 'Huruf isi (body)' },
	{ value: 'script', label: 'Huruf tulisan tangan (script)' }
];

export const TEKS_ALIGN_OPTIONS: FieldOption[] = [
	{ value: 'kiri', label: 'Kiri' },
	{ value: 'tengah', label: 'Tengah' },
	{ value: 'kanan', label: 'Kanan' }
];

/** Warna teks yang selalu tersedia (kunci token dasar tema). */
export const TEKS_COLOR_BASE: FieldOption[] = [
	{ value: 'teks', label: 'Warna teks' },
	{ value: 'aksen', label: 'Warna aksen' },
	{ value: 'muted', label: 'Samar (muted)' }
];

/** Warna teks yang hanya sah bila tema mendefinisikan swatch-nya. */
export const TEKS_COLOR_SWATCH: FieldOption[] = [
	{ value: 'sogan', label: 'Sogan' },
	{ value: 'redup', label: 'Redup' }
];

export const GAMBAR_RADIUS_OPTIONS: FieldOption[] = [
	{ value: 'tema', label: 'Ikuti tema' },
	{ value: 'sharp', label: 'Tajam' },
	{ value: 'round', label: 'Membulat' },
	{ value: 'lingkaran', label: 'Lingkaran' }
];

export const GAMBAR_BORDER_OPTIONS: FieldOption[] = [
	{ value: 'tidak', label: 'Tanpa bingkai' },
	{ value: 'aksen', label: 'Bingkai aksen' }
];

export const STIKER_SIZE_OPTIONS: FieldOption[] = [
	{ value: 'kecil', label: 'Kecil' },
	{ value: 'sedang', label: 'Sedang' },
	{ value: 'besar', label: 'Besar' }
];

/** 35 set ornamen server (enum skema) dengan nama ramah untuk pemilih. */
export const STIKER_SETS: FieldOption[] = [
	{ value: 'alamanda', label: 'Alamanda' },
	{ value: 'anggrek', label: 'Anggrek' },
	{ value: 'bugenvil', label: 'Bugenvil' },
	{ value: 'bulan', label: 'Bulan (Islami)' },
	{ value: 'cakram', label: 'Cakram (Retro)' },
	{ value: 'dahlia', label: 'Dahlia' },
	{ value: 'enggang', label: 'Enggang (Dayak)' },
	{ value: 'flamboyan', label: 'Flamboyan' },
	{ value: 'floral', label: 'Floral' },
	{ value: 'garis', label: 'Garis' },
	{ value: 'geometri', label: 'Geometri (Islami)' },
	{ value: 'kamboja', label: 'Kamboja (Bali)' },
	{ value: 'kamelia', label: 'Kamelia' },
	{ value: 'kota', label: 'Kota (Modern)' },
	{ value: 'kuas', label: 'Kuas (Lukis)' },
	{ value: 'lavender', label: 'Lavender' },
	{ value: 'mawar', label: 'Mawar' },
	{ value: 'mega-mendung', label: 'Mega Mendung' },
	{ value: 'mei-hua', label: 'Mei Hua' },
	{ value: 'melati', label: 'Melati' },
	{ value: 'merpati', label: 'Merpati' },
	{ value: 'modern', label: 'Modern' },
	{ value: 'ondel', label: 'Ondel (Betawi)' },
	{ value: 'paes', label: 'Paes (Jawa)' },
	{ value: 'pinto-aceh', label: 'Pinto Aceh' },
	{ value: 'sakura', label: 'Sakura' },
	{ value: 'siger', label: 'Siger (Sunda)' },
	{ value: 'songket', label: 'Songket (Palembang)' },
	{ value: 'sulam', label: 'Sulam (Melayu)' },
	{ value: 'suntiang', label: 'Suntiang (Minang)' },
	{ value: 'surat', label: 'Surat (Klasik)' },
	{ value: 'tapis', label: 'Tapis (Lampung)' },
	{ value: 'teratai', label: 'Teratai' },
	{ value: 'ukiran', label: 'Ukiran' },
	{ value: 'ulos', label: 'Ulos (Batak)' }
];

export const TOMBOL_STYLE_OPTIONS: FieldOption[] = [
	{ value: 'penuh', label: 'Penuh' },
	{ value: 'garis', label: 'Garis (outline)' }
];

export const PEMISAH_STYLE_OPTIONS: FieldOption[] = [
	{ value: 'garis', label: 'Garis' },
	{ value: 'ornamen', label: 'Ornamen' },
	{ value: 'titik', label: 'Titik-titik' }
];

/**
 * Lebar efektif stiker ORNAMEN (%) per size — cerminan persis peta
 * server (render.bandStickerWidthPct = invitations.stickerWidthPct):
 * renderer menggambar stiker ornamen selebar persen ini dan validator
 * menolak x + lebar efektif > 100, jadi jepitan UI harus sama persis.
 */
export const STIKER_EFF_W: Record<string, number> = {
	kecil: 30,
	sedang: 55,
	besar: 85
};

/** Tinggi px karakter per size di server (render.CharacterSizePx). */
const CHAR_SIZE_PX: Record<string, number> = { kecil: 96, sedang: 144, besar: 208 };
/** Lebar bidang nominal server (invitations.bandNominalWidthPx). */
const BAND_NOMINAL_W_PX = 520;

/**
 * Lebar efektif stiker POSE (%) — server menilainya BUKAN dari persen
 * tetap: renderer menggambar pose dalam px (tinggi CharacterSizePx,
 * rasio SVG 220/260) dan validator menghitung lebar efektifnya sebagai
 * CharacterSizePx(size) × (220/260) / 520 × 100 (invitations.bebas
 * effWidthPct). Cerminan rumus yang sama di sini: ≈15,6 / 23,4 / 33,8 —
 * jauh lebih ramping daripada stiker ornamen pada size yang sama.
 */
function poseEffW(size: string): number {
	const px = CHAR_SIZE_PX[size] ?? CHAR_SIZE_PX.sedang;
	return ((px * (220 / 260)) / BAND_NOMINAL_W_PX) * 100;
}

export const POSE_EFF_W: Record<string, number> = {
	kecil: poseEffW('kecil'),
	sedang: poseEffW('sedang'),
	besar: poseEffW('besar')
};

export const KIND_LABELS: Record<BebasKind, string> = {
	teks: 'Teks',
	gambar: 'Gambar',
	stiker: 'Stiker',
	tombol: 'Tombol',
	pemisah: 'Pemisah'
};

const KINDS: BebasKind[] = ['teks', 'gambar', 'stiker', 'tombol', 'pemisah'];

export function hasWidth(el: BebasElement): boolean {
	return el.kind !== 'stiker';
}

export function minWidth(el: BebasElement): number {
	return el.kind === 'tombol' ? BAND_MIN_W_TOMBOL : BAND_MIN_W;
}

/** Lebar efektif elemen (%) — stiker dari enum size (pose ≠ ornamen), sisanya dari w. */
export function effWidth(el: BebasElement): number {
	if (el.kind === 'stiker') {
		const size = el.size ?? 'sedang';
		return el.pose ? (POSE_EFF_W[size] ?? POSE_EFF_W.sedang) : (STIKER_EFF_W[size] ?? STIKER_EFF_W.sedang);
	}
	return typeof el.w === 'number' ? el.w : BAND_MIN_W;
}

export function clampNum(v: number, min: number, max: number): number {
	if (!Number.isFinite(v)) return min;
	return Math.min(max, Math.max(min, v));
}

/** Bulatkan ke kelipatan 5 — snap kasar seret yang disengaja (§4.3). */
export function snap5(v: number): number {
	return Math.round(v / 5) * 5;
}

/**
 * Paksa elemen tetap di dalam bidang mengikuti aturan server:
 * x 0–100, y 0–95, lebar ≥ minimum per kind, x + lebar ≤ 100.
 * Dipakai setiap patch agar UI tidak pernah menawarkan geometri yang
 * pasti ditolak — penolakan server tetap diterjemahkan di Editor.
 */
export function clampBebasElement(el: BebasElement): BebasElement {
	const out = { ...el };
	out.y = clampNum(out.y, 0, BAND_MAX_Y);
	if (hasWidth(out)) {
		const min = minWidth(out);
		out.w = clampNum(typeof out.w === 'number' ? out.w : min, min, 100);
		out.x = clampNum(out.x, 0, 100 - (out.w ?? min));
	} else {
		out.x = clampNum(out.x, 0, 100 - effWidth(out));
	}
	return out;
}

/** Elemen baru dengan bawaan aman per kind (gambar diisi dari pemilih). */
export function newBebasElement(kind: BebasKind, assetId?: string): BebasElement {
	switch (kind) {
		case 'teks':
			return { kind, x: 10, y: 10, w: 80, text: 'Teks baru', size: 'normal', font: 'body', align: 'tengah', color: 'teks' };
		case 'gambar':
			return { kind, x: 20, y: 20, w: 60, assetId: assetId ?? '', radius: 'tema', border: 'tidak' };
		case 'stiker':
			return { kind, x: 35, y: 35, set: 'floral', size: 'sedang' };
		case 'tombol':
			return { kind, x: 25, y: 82, w: 50, label: 'Kunjungi', url: 'https://', style: 'penuh' };
		case 'pemisah':
			return { kind, x: 10, y: 50, w: 80, style: 'garis' };
	}
}

function labelOf(options: FieldOption[], value: string | undefined, fallback: string): string {
	return options.find((o) => o.value === value)?.label ?? fallback;
}

function truncate(s: string, n: number): string {
	return s.length > n ? s.slice(0, n - 1) + '…' : s;
}

/** Nama otomatis elemen untuk daftar ("Teks — 'Dua Hati…'"). */
export function elementName(el: BebasElement): string {
	switch (el.kind) {
		case 'teks':
			return `Teks — “${truncate((el.text ?? '').trim() || 'kosong', 20)}”`;
		case 'gambar':
			return 'Gambar';
		case 'stiker':
			return el.pose
				? `Stiker — Pose ${labelOf(POSE_OPTIONS, el.pose, el.pose)}`
				: `Stiker — Set ${labelOf(STIKER_SETS, el.set, el.set ?? '')}`;
		case 'tombol':
			return `Tombol — “${truncate((el.label ?? '').trim() || 'tanpa label', 20)}”`;
		case 'pemisah':
			return `Pemisah — ${labelOf(PEMISAH_STYLE_OPTIONS, el.style, el.style ?? 'garis')}`;
	}
}

/** Baca config.elements secara defensif — hanya elemen berbentuk sah. */
export function parseElements(config: Record<string, unknown>): BebasElement[] {
	const raw = config.elements;
	if (!Array.isArray(raw)) return [];
	const out: BebasElement[] = [];
	for (const item of raw) {
		if (!item || typeof item !== 'object') continue;
		const el = item as Record<string, unknown>;
		if (!KINDS.includes(el.kind as BebasKind)) continue;
		if (typeof el.x !== 'number' || typeof el.y !== 'number') continue;
		out.push(el as unknown as BebasElement);
	}
	return out;
}
