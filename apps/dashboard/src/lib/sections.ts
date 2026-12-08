// Katalog section editor — cerminan packages/schemas/*.json (server adalah
// sumber kebenaran; skema di sini hanya untuk membangun form. Validasi akhir
// selalu di server; pesan error server ditampilkan apa adanya).
// 14 tipe: 9 default undangan baru + character, video, mixed-gallery,
// livestream yang bisa ditambahkan dari editor, dan bebas (Block Bebas
// Fase B) yang formnya digantikan FreeBandEditor — lihat lib/bebas.ts.

export type FieldKind =
	| 'text'
	| 'textarea'
	| 'number'
	| 'checkbox'
	| 'select'
	| 'asset'
	| 'asset-multi'
	| 'story-entries'
	| 'mixed-items'
	| 'event-kinds'
	| 'date';

export interface FieldOption {
	value: string;
	label: string;
}

export interface FieldSpec {
	key: string;
	label: string;
	kind: FieldKind;
	hint?: string;
	maxLength?: number;
	min?: number;
	max?: number;
	options?: FieldOption[];
	assetKind?: 'image' | 'video';
	required?: boolean;
	placeholder?: string;
	/** Khusus select bernilai angka (cth. gallery.columns: skema menuntut
	 *  integer, bukan string) — SectionForm menulis Number, bukan string. */
	numeric?: boolean;
}

export interface SectionTypeDef {
	type: string;
	label: string;
	desc: string;
	fields: FieldSpec[];
	defaultConfig: Record<string, unknown>;
}

const POSES: FieldOption[] = [
	{ value: 'sapa', label: 'Menyapa' },
	{ value: 'sembah', label: 'Sembah' },
	{ value: 'berdua', label: 'Berdua' },
	{ value: 'tunjuk', label: 'Menunjuk' },
	{ value: 'berjalan', label: 'Berjalan' },
	{ value: 'beri', label: 'Memberi' },
	{ value: 'senyum', label: 'Tersenyum' },
	{ value: 'dadah', label: 'Melambai (dadah)' }
];

/** Pose karakter untuk pemilih lain (mis. elemen stiker Block Bebas). */
export const POSE_OPTIONS: FieldOption[] = POSES;

export const EVENT_KINDS: FieldOption[] = [
	{ value: 'akad', label: 'Akad' },
	{ value: 'resepsi', label: 'Resepsi' },
	{ value: 'ngunduh', label: 'Ngunduh Mantu' },
	{ value: 'lainnya', label: 'Lainnya' }
];

export const SECTION_TYPES: SectionTypeDef[] = [
	{
		type: 'cover',
		label: 'Cover',
		desc: 'Halaman pembuka undangan — judul, latar, dan hitung mundur.',
		defaultConfig: { latar: 'ornamen', showCountdown: true },
		fields: [
			{ key: 'title', label: 'Judul cover', kind: 'text', maxLength: 160, placeholder: 'cth. Sela & Dimas' },
			{ key: 'subtitle', label: 'Subjudul', kind: 'text', maxLength: 160, placeholder: 'cth. 20 Juni 2027 · Jakarta' },
			{
				key: 'latar', label: 'Latar cover', kind: 'select',
				options: [
					{ value: 'ornamen', label: 'Ornamen tema' },
					{ value: 'foto', label: 'Foto' },
					{ value: 'video', label: 'Video (butuh kuota video paket)' }
				]
			},
			{ key: 'bgAssetId', label: 'Foto latar', kind: 'asset', assetKind: 'image', hint: 'Dipakai bila latar = Foto.' },
			{ key: 'videoAssetId', label: 'Video latar', kind: 'asset', assetKind: 'video', hint: 'Dipakai bila latar = Video. Wajib ada poster? Tidak — poster diatur di section Video.' },
			{ key: 'characterPose', label: 'Pose karakter di cover', kind: 'select', options: POSES.filter((p) => ['sapa', 'sembah', 'berdua', 'dadah'].includes(p.value)) },
			{
				key: 'charSize', label: 'Ukuran karakter', kind: 'select',
				options: [
					{ value: 'kecil', label: 'Kecil' },
					{ value: 'sedang', label: 'Sedang' },
					{ value: 'besar', label: 'Besar' }
				]
			},
			{
				key: 'valign', label: 'Posisi vertikal', kind: 'select',
				options: [
					{ value: 'atas', label: 'Atas' },
					{ value: 'tengah', label: 'Tengah' },
					{ value: 'bawah', label: 'Bawah' }
				]
			},
			{ key: 'showCountdown', label: 'Tampilkan hitung mundur', kind: 'checkbox' }
		]
	},
	{
		type: 'couple',
		label: 'Mempelai',
		desc: 'Nama, foto, dan orang tua kedua mempelai.',
		defaultConfig: { showParents: true, layout: 'potret' },
		fields: [
			{
				key: 'layout', label: 'Tata letak', kind: 'select',
				options: [
					{ value: 'potret', label: 'Potret (foto besar)' },
					{ value: 'kartu', label: 'Kartu' },
					{ value: 'berdampingan', label: 'Berdampingan' }
				]
			},
			{
				key: 'order', label: 'Urutan', kind: 'select',
				options: [
					{ value: 'wanita-dulu', label: 'Wanita dulu' },
					{ value: 'pria-dulu', label: 'Pria dulu' }
				]
			},
			{ key: 'showParents', label: 'Tampilkan nama orang tua', kind: 'checkbox' },
			{ key: 'bridePhotoAssetId', label: 'Foto mempelai wanita', kind: 'asset', assetKind: 'image' },
			{ key: 'groomPhotoAssetId', label: 'Foto mempelai pria', kind: 'asset', assetKind: 'image' }
		]
	},
	{
		type: 'events',
		label: 'Acara',
		desc: 'Rangkaian acara (akad, resepsi, …) beserta peta dan kalender.',
		defaultConfig: { showMaps: true, showCalendar: true },
		fields: [
			{
				key: 'style', label: 'Gaya kartu', kind: 'select',
				options: [
					{ value: 'kartu', label: 'Kartu' },
					{ value: 'garis', label: 'Garis' }
				]
			},
			{ key: 'kinds', label: 'Acara yang ditampilkan', kind: 'event-kinds', hint: 'Kosong = tampilkan semua acara dari tab Data.' },
			{ key: 'showMaps', label: 'Tampilkan tombol peta', kind: 'checkbox' },
			{ key: 'showCalendar', label: 'Tampilkan tombol simpan ke kalender', kind: 'checkbox' }
		]
	},
	{
		type: 'gallery',
		label: 'Galeri Foto',
		desc: 'Kumpulan foto — dibatasi kuota galeri paket.',
		defaultConfig: { layout: 'grid', assetIds: [] },
		fields: [
			{
				key: 'layout', label: 'Tata letak', kind: 'select',
				options: [
					{ value: 'grid', label: 'Grid' },
					{ value: 'masonry', label: 'Masonry' },
					{ value: 'slider', label: 'Slider' }
				]
			},
			{
				key: 'columns', label: 'Jumlah kolom', kind: 'select', numeric: true,
				options: [
					{ value: '2', label: '2 kolom' },
					{ value: '3', label: '3 kolom' }
				]
			},
			{
				key: 'ratio', label: 'Rasio foto', kind: 'select',
				options: [
					{ value: 'potret', label: 'Potret' },
					{ value: 'landscape', label: 'Landscape' },
					{ value: 'kotak', label: 'Kotak' }
				]
			},
			{ key: 'assetIds', label: 'Foto galeri', kind: 'asset-multi', assetKind: 'image', hint: 'Jumlah foto dibatasi kuota galeri paketmu.' },
			{ key: 'showCaptions', label: 'Tampilkan keterangan foto', kind: 'checkbox' }
		]
	},
	{
		type: 'story',
		label: 'Cerita Kami',
		desc: 'Linimasa perjalanan — sampai 20 entri.',
		defaultConfig: { entries: [] },
		fields: [
			{
				key: 'linePosition', label: 'Posisi garis', kind: 'select',
				options: [
					{ value: 'kiri', label: 'Kiri' },
					{ value: 'tengah', label: 'Tengah' }
				]
			},
			{ key: 'entries', label: 'Entri cerita', kind: 'story-entries', hint: 'Setiap entri: tahun, judul, dan isi cerita.' }
		]
	},
	{
		type: 'rsvp',
		label: 'RSVP',
		desc: 'Form konfirmasi kehadiran tamu.',
		defaultConfig: { showGuestCount: true, maxGuests: 2 },
		fields: [
			{ key: 'note', label: 'Catatan untuk tamu', kind: 'textarea', maxLength: 300 },
			{ key: 'deadline', label: 'Batas akhir RSVP', kind: 'date', hint: 'Format: YYYY-MM-DD. Kosong = tanpa batas.' },
			{ key: 'maxGuests', label: 'Maks. jumlah tamu per RSVP', kind: 'number', min: 1, max: 20 },
			{ key: 'showGuestCount', label: 'Tampilkan pilihan jumlah tamu', kind: 'checkbox' }
		]
	},
	{
		type: 'wishes',
		label: 'Ucapan',
		desc: 'Dinding ucapan tamu — ucapan baru masuk antrean moderasi.',
		defaultConfig: { moderated: true, limit: 20 },
		fields: [
			{ key: 'limit', label: 'Jumlah ucapan yang ditampilkan', kind: 'number', min: 1, max: 50 },
			{ key: 'moderated', label: 'Moderasi ucapan (baru masuk antrean dulu)', kind: 'checkbox' },
			{ key: 'showCount', label: 'Tampilkan jumlah ucapan', kind: 'checkbox' }
		]
	},
	{
		type: 'gift',
		label: 'Amplop Digital',
		desc: 'Rekening & QR hadiah — isi rekening diatur di tab Data.',
		defaultConfig: { showAccounts: true, showQR: true },
		fields: [
			{ key: 'note', label: 'Catatan amplop', kind: 'textarea', maxLength: 300 },
			{ key: 'showAccounts', label: 'Tampilkan rekening', kind: 'checkbox' },
			{ key: 'showQR', label: 'Tampilkan QR', kind: 'checkbox' }
		]
	},
	{
		type: 'closing',
		label: 'Penutup',
		desc: 'Kata penutup undangan.',
		defaultConfig: { showCharacter: true, characterPose: 'dadah' },
		fields: [
			{ key: 'text', label: 'Teks penutup', kind: 'textarea', maxLength: 500 },
			{ key: 'showCharacter', label: 'Tampilkan karakter', kind: 'checkbox' },
			{
				key: 'characterPose', label: 'Pose karakter penutup', kind: 'select',
				options: [
					{ value: 'dadah', label: 'Melambai (dadah)' },
					{ value: 'sembah', label: 'Sembah' }
				]
			}
		]
	},
	{
		type: 'character',
		label: 'Karakter Animasi',
		desc: 'Karakter adat beranimasi — maksimal 3 per undangan.',
		defaultConfig: { pose: 'sembah', position: 'tengah', size: 'sedang' },
		fields: [
			{ key: 'pose', label: 'Pose', kind: 'select', options: POSES, required: true },
			{
				key: 'position', label: 'Posisi', kind: 'select',
				options: [
					{ value: 'kiri', label: 'Kiri' },
					{ value: 'tengah', label: 'Tengah' },
					{ value: 'kanan', label: 'Kanan' }
				]
			},
			{
				key: 'size', label: 'Ukuran', kind: 'select',
				options: [
					{ value: 'kecil', label: 'Kecil' },
					{ value: 'sedang', label: 'Sedang' },
					{ value: 'besar', label: 'Besar' }
				]
			}
		]
	},
	{
		type: 'video',
		label: 'Video',
		desc: 'Video cerita/pengumuman — memakai kuota video paket dan wajib punya poster.',
		defaultConfig: { peran: 'cerita' },
		fields: [
			{ key: 'title', label: 'Judul video', kind: 'text', maxLength: 120, required: true, placeholder: 'cth. Kisah Kami' },
			{ key: 'assetId', label: 'Berkas video', kind: 'asset', assetKind: 'video', required: true },
			{
				key: 'peran', label: 'Peran video', kind: 'select', required: true,
				options: [
					{ value: 'latar-cover', label: 'Latar cover' },
					{ value: 'cerita', label: 'Cerita' },
					{ value: 'pengumuman', label: 'Pengumuman (save the date)' }
				]
			},
			{ key: 'posterAssetId', label: 'Poster video (wajib saat publish)', kind: 'asset', assetKind: 'image', hint: 'Gambar yang tampil sebelum video diputar. Publish menolak video tanpa poster.' },
			{ key: 'storyText', label: 'Teks cerita', kind: 'textarea', maxLength: 1000 }
		]
	},
	{
		type: 'mixed-gallery',
		label: 'Galeri Campuran',
		desc: 'Galeri foto + video dalam satu grid — sampai 24 item.',
		defaultConfig: { items: [] },
		fields: [
			{ key: 'items', label: 'Item galeri', kind: 'mixed-items', hint: 'Setiap item: jenis (foto/video), aset, dan keterangan. Item video memakai kuota video.' },
			{ key: 'coverIndex', label: 'Indeks item sampul', kind: 'number', min: 0, hint: '0 = item pertama sebagai sampul.' }
		]
	},
	{
		// Block Bebas (Fase B): fields sengaja kosong — konfigurasi diedit
		// FreeBandEditor (bidang seret + stepper), bukan SectionForm. Entri
		// katalog tetap perlu agar label, penambahan block, dan hitungan
		// batas 6 bidang bekerja lewat jalur yang sama.
		type: 'bebas',
		label: 'Block Bebas',
		desc: 'Bidang elemen bebas — susun teks, foto, stiker, tombol dengan posisimu sendiri.',
		defaultConfig: { ratio: 'potret', surface: 'dasar', elements: [] },
		fields: []
	},
	{
		type: 'livestream',
		label: 'Live Streaming',
		desc: 'Sematkan siaran langsung — butuh paket Tingkat 2+.',
		defaultConfig: {},
		fields: [
			{ key: 'title', label: 'Judul siaran', kind: 'text', maxLength: 120 },
			{ key: 'url', label: 'URL embed siaran (https)', kind: 'text', maxLength: 500, placeholder: 'https://…' },
			{ key: 'fallbackUrl', label: 'URL cadangan (https)', kind: 'text', maxLength: 500, placeholder: 'https://…' }
		]
	}
];

// ---- Fase A "Atur Tampilan" (design/editor-evolution.md §3) ----
// Enum per-tipe §3.3 (gelombang 2) juga sudah berkontrol di katalog di
// atas: cover.charSize/valign, couple.layout "berdampingan" + couple.order,
// gallery.columns (integer)/ratio, events.style, story.linePosition —
// cerminan persis enum skema per tipe; tidak masuk defaultConfig, jadi
// bawaan = kunci absen (= perilaku renderer bawaan).
// Objek `display` bersama di config semua section + timpaan teks
// eyebrow/heading di section berjudul. Cerminan
// packages/schemas/section-config.schema.json ($defs.display) dan properti
// eyebrow/heading di skema per tipe — server tetap sumber kebenaran:
// nilai di luar enum ditolak skema, dan display.accent dirujuk-silang ke
// swatches tema undangan (accent yang tidak didefinisikan tema = 400).
// TIDAK ada nilai mentah (hex/px/CSS) yang bisa diketik pengguna di sini.

export type DisplayKey = 'align' | 'spacing' | 'titleSize' | 'accent' | 'surface' | 'ornament';

export interface SectionDisplay {
	align?: string;
	spacing?: string;
	titleSize?: string;
	accent?: string;
	surface?: string;
	ornament?: string;
}

/** Field select display (accent dirender khusus sebagai chip swatch). */
export const DISPLAY_FIELDS: { key: DisplayKey; label: string; options: FieldOption[] }[] = [
	{
		key: 'align',
		label: 'Perataan teks',
		options: [
			{ value: 'kiri', label: 'Kiri' },
			{ value: 'tengah', label: 'Tengah' },
			{ value: 'kanan', label: 'Kanan' }
		]
	},
	{
		key: 'spacing',
		label: 'Jarak atas–bawah',
		options: [
			{ value: 'rapat', label: 'Rapat' },
			{ value: 'normal', label: 'Normal' },
			{ value: 'longgar', label: 'Longgar' }
		]
	},
	{
		key: 'titleSize',
		label: 'Ukuran judul section',
		options: [
			{ value: 'kecil', label: 'Kecil' },
			{ value: 'normal', label: 'Normal' },
			{ value: 'besar', label: 'Besar' }
		]
	},
	{
		key: 'surface',
		label: 'Latar section',
		options: [
			{ value: 'dasar', label: 'Dasar (ikuti tema)' },
			{ value: 'kartu', label: 'Kartu' },
			{ value: 'aksen-lembut', label: 'Aksen lembut' }
		]
	},
	{
		key: 'ornament',
		label: 'Ornamen di section ini',
		options: [
			{ value: 'warisan', label: 'Ikuti tema' },
			{ value: 'penuh', label: 'Penuh' },
			{ value: 'ringan', label: 'Ringan' },
			{ value: 'sembunyi', label: 'Sembunyikan' }
		]
	}
];

/** Kunci swatch yang bisa dirujuk display.accent selain "tema". */
export const ACCENT_SWATCH_KEYS = ['aksen', 'sogan', 'redup'] as const;

export const ACCENT_LABELS: Record<string, string> = {
	tema: 'Warna tema',
	aksen: 'Aksen',
	sogan: 'Sogan',
	redup: 'Redup'
};

/** Satu pilihan warna aksen yang BENAR-BENAR tersedia di tema aktif. */
export interface AccentChoice {
	key: string;
	label: string;
	hex?: string;
}

/** Tipe section yang punya eyebrow/heading yang bisa ditimpa (skema per tipe). */
export const TITLED_SECTION_TYPES = [
	'couple',
	'events',
	'gallery',
	'story',
	'video',
	'mixed-gallery',
	'rsvp',
	'wishes',
	'gift',
	'livestream',
	'closing'
];

const HEX_RE = /^#[0-9A-Fa-f]{6}$/;

/**
 * Baca token tema (ThemeDTO.tokens, bentuk bebas dari server) secara
 * defensif: hanya hex #RRGGBB sah yang diambil. Mengembalikan warna aksen
 * tema + peta swatch kurasi (kunci aksen/sogan/redup) yang didefinisikan
 * tema itu — dasar daftar pilihan display.accent di editor.
 */
export function parseThemeTokens(tokens: unknown): {
	accentHex?: string;
	swatches: Record<string, string>;
} {
	const out: { accentHex?: string; swatches: Record<string, string> } = { swatches: {} };
	if (!tokens || typeof tokens !== 'object') return out;
	const t = tokens as Record<string, unknown>;
	const colors = t.colors;
	if (colors && typeof colors === 'object') {
		const accent = (colors as Record<string, unknown>).accent;
		if (typeof accent === 'string' && HEX_RE.test(accent)) out.accentHex = accent;
	}
	const sw = t.swatches;
	if (sw && typeof sw === 'object') {
		for (const k of ACCENT_SWATCH_KEYS) {
			const v = (sw as Record<string, unknown>)[k];
			if (typeof v === 'string' && HEX_RE.test(v)) out.swatches[k] = v;
		}
	}
	return out;
}

export const SECTION_TYPE_MAP: Record<string, SectionTypeDef> = Object.fromEntries(
	SECTION_TYPES.map((t) => [t.type, t])
);

export function sectionLabel(type: string): string {
	return SECTION_TYPE_MAP[type]?.label ?? type;
}

// ---- Tema & preset gerak. Daftar tema hidup diambil editor dari
// GET /v1/themes (katalog DB, 40 tema sejak seed 00015); THEMES di bawah
// hanya FALLBACK statis (2 tema awal) bila fetch katalog gagal. ----
export interface ThemeDef {
	slug: string;
	name: string;
	category: string;
	desc: string;
	/** Warna aksen tema (dari token server) — titik warna chip "Warna tema". */
	accentHex?: string;
	/** Swatch kurasi yang didefinisikan tema ini (kunci → hex). */
	swatches?: Record<string, string>;
}

export const THEMES: ThemeDef[] = [
	{ slug: 'arunika', name: 'Arunika', category: 'modern', desc: 'Modern — palet pinus/emas brand, ornamen floral ringan.' },
	{ slug: 'siger-emas', name: 'Siger Emas', category: 'adat', desc: 'Adat Sunda — siger, ronce melati, iket & keris.' }
];

export const MOTION_PRESETS = [
	{ value: 'hening', label: 'Hening', desc: 'Hampir tanpa gerak — tenang dan ringan.' },
	{ value: 'lembut', label: 'Lembut', desc: 'Gerakan halus, standar.' },
	{ value: 'semarak', label: 'Semarak', desc: 'Gerakan paling hidup, tetap dalam anggaran gerak.' }
] as const;

export const ATTENDANCE_LABEL: Record<string, string> = {
	attending: 'Hadir',
	declined: 'Tidak hadir'
};

export function attendanceLabel(v: string): string {
	return ATTENDANCE_LABEL[v] ?? v;
}

export const EVENT_KIND_LABEL: Record<string, string> = Object.fromEntries(
	EVENT_KINDS.map((k) => [k.value, k.label])
);

export function eventKindLabel(v: string): string {
	return EVENT_KIND_LABEL[v] ?? v;
}
