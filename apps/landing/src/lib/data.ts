// Data landing — SATU sumber kebenaran untuk harga, tema, fitur, dan FAQ.
//
// HARGA SEMENTARA (PRD-v2 §3): seluruh angka paket adalah keputusan sementara
// tim; harga final, nama paket final, dan masa aktif final diputuskan owner
// setelah development selesai. Jangan sajikan angka di sini sebagai "harga
// final" di materi apa pun.
// TEMA: 40 tema benar-benar ada di dashboard (seed migrasi 00009 + 00015,
// matriks design/theme-matrix-40.md) dan statusnya "jadi". Kejujuran yang
// tetap berlaku: palet/font/radius semua tema aktif penuh, dan sejak
// batch tema 2 SELURUH set ornamen (34 set) & set busana karakter yang
// dipetakan matriks sudah digambar asli — tidak ada lagi tema yang tampil
// dengan ornamen/busana fallback. Sejak diferensiasi tema v2 gelombang 1
// (migrasi 00019) tiap tema juga membawa sumbu struktural yang BENAR-
// BENAR dikonsumsi renderer: penempatan ornamen (cover/kepala section/
// pembagi/penuh), bentuk bingkai foto, ritme latar antar-section,
// tekstur, dan skala huruf — field `variant` di bawah merangkum sumbu
// itu per tema. Sejak gelombang 2 (migrasi 00020) token `layout` juga
// BENAR-BENAR dikonsumsi renderer sebagai struktur cover (penuh =
// foto layar-penuh + lembar teks di bawah, belah = dua panel
// media/teks, lengkung = bingkai & panel media lengkung gapura;
// `gelap` tetap palet sinematik) dan tiap tema membawa gerak tanda
// tangan (motion.signature) khas keluarganya — jadi deskriptor cover
// & gerak di `variant` sekarang BOLEH diklaim, persis sejauh yang
// dirender. Catatan per tema tetap TIDAK BOLEH mengklaim ornamen/
// busana yang tidak digambar sebagai ada.
// FITUR: status "jadi" = sudah dibangun & terverifikasi di sprint berjalan;
// "segera" = masuk cakupan rilis awal PRD-v2 tapi belum dibangun.

export const SITE_URL = 'https://platform.id'; // PLACEHOLDER: domain final diputuskan owner (§9 PRD-v2)
export const APP_URL = 'https://app.platform.id'; // PLACEHOLDER: host dashboard, satu origin dengan API
export const REGISTER_URL = `${APP_URL}/daftar`;
export const LOGIN_URL = `${APP_URL}/masuk`;

export type PackageTier = {
	slug: string;
	name: string;
	price: number;
	strike: number;
	vidingCompare: string;
	cheaperPct: number;
	active: string;
	blast: number;
	gallery: string;
	themes: string;
	egift: string;
	qrCheckin: boolean;
	dualLang: boolean;
	livestream: boolean;
	customDomain: boolean;
	invitations: string;
	support: string;
	anchor?: boolean;
};

export const PACKAGES: PackageTier[] = [
	{
		slug: 'tingkat-1',
		name: 'Tingkat 1',
		price: 149000,
		strike: 199000,
		vidingCompare: 'Basic Rp 300.000',
		cheaperPct: 50,
		active: '12 bulan',
		blast: 25,
		gallery: '50 aset foto',
		themes: 'Standar + pilihan Premium',
		egift: 'E-Gift / E-Angpao',
		qrCheckin: false,
		dualLang: false,
		livestream: false,
		customDomain: false,
		invitations: '1 undangan',
		support: 'CS WA jam operasional'
	},
	{
		slug: 'tingkat-2',
		name: 'Tingkat 2',
		price: 299000,
		strike: 399000,
		vidingCompare: 'Intimate Rp 670.000',
		cheaperPct: 55,
		active: '12 bulan',
		blast: 100,
		gallery: '100 aset + 1 video',
		themes: 'Semua Premium & Adat',
		egift: 'E-Gift + Printed E-Angpao penuh',
		qrCheckin: true,
		dualLang: true,
		livestream: true,
		customDomain: false,
		invitations: '1 undangan',
		support: 'CS WA jam operasional',
		anchor: true
	},
	{
		slug: 'tingkat-3',
		name: 'Tingkat 3',
		price: 449000,
		strike: 599000,
		vidingCompare: 'Royal Rp 850.000',
		cheaperPct: 47,
		active: 'Selamanya',
		blast: 200,
		gallery: 'Tanpa batas wajar + 3 video',
		themes: 'Semua + akses awal tema baru',
		egift: 'E-Gift + Printed E-Angpao penuh',
		qrCheckin: true,
		dualLang: true,
		livestream: true,
		customDomain: true,
		invitations: '2 undangan (akad + ngunduh mantu)',
		support: 'Prioritas'
	}
];

export const INCLUDED_ALL = [
	'Tamu tanpa batas',
	'RSVP anti-duplikat + ucapan + moderasi',
	'Split Invitation',
	'Link personal per tamu (token)',
	'QR code tamu',
	'Musik latar',
	'Love story',
	'Multi-acara + Maps + Calendar',
	'Editor template + unlimited revision',
	'Dashboard + checklist onboarding',
	'Manajemen tamu + impor/ekspor',
	'Ganti subdomain self-serve 3×'
];

export type Addon = { name: string; price: string; note: string };
export const ADDONS: Addon[] = [
	{ name: 'Tambah WA Blast 100 pesan', price: 'Rp 79.000', note: 'Di atas kuota paket' },
	{ name: 'Dibuatkan Admin', price: 'Rp 149.000', note: 'Kami yang merakitkan undanganmu' },
	{ name: 'Desain Kustom', price: 'Rp 599.000', note: 'Desain dibuat khusus, bukan setup template' },
	{ name: 'Express (publish dibantu <24 jam)', price: 'Rp 50.000', note: 'Pola add-on Attari' },
	{ name: 'Custom Domain (di luar Tingkat 3)', price: 'Rp 75.000/tahun', note: 'Domain milikmu, kami yang memasang' },
	{ name: 'Perpanjangan masa aktif 12 bulan', price: 'Rp 49.000', note: 'Untuk Tingkat 1/2' },
	{ name: 'Tambah undangan kedua', price: 'Rp 99.000', note: 'Ngunduh mantu / acara keluarga' },
	{ name: 'Ganti Tema Premium', price: 'Rp 25.000', note: 'Gratis 1× di Tingkat 2 ke atas' }
];

export type Theme = {
	slug: string;
	name: string;
	category: string;
	variant: string;
	// Token nyata dari seed migrasi 00009 + 00015 (semua tema di katalog).
	tokens?: { bg: string; surface: string; text: string; accent: string; muted: string };
	status: 'jadi' | 'produksi';
	note: string;
};

export const THEMES: Theme[] = [
	{
		slug: 'arunika',
		name: 'Arunika',
		category: 'Modern',
		variant: 'Cover foto penuh · gerak geser tegas · huruf editorial · foto kotak · ritme panel',
		tokens: { bg: '#FBF7F0', surface: '#FFFFFF', text: '#24382E', accent: '#C6A15B', muted: '#7A6F63' },
		status: 'jadi',
		note: 'Garis matahari terbit tipis; display tegas, tanpa font script. Tema modern paling bersahabat.'
	},
	{
		slug: 'siger-emas',
		name: 'Siger Emas',
		category: 'Adat — Sunda',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FBF3EC', surface: '#FFF9F2', text: '#3B2413', accent: '#7A4A2B', muted: '#8A6B4F' },
		status: 'jadi',
		note: 'Siger 7 kembang goyang, ronce melati, karakter pasangan bersiger SVG — tema jangkar kami.'
	},
	{
		slug: 'paes-ageng',
		name: 'Paes Ageng',
		category: 'Adat — Jawa',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#171310', surface: '#241B14', text: '#F3E7D3', accent: '#C9A24B', muted: '#B09A7C' },
		status: 'jadi',
		note: 'Cover beludru gelap; ornamen kawung & spiral ukiran keraton garis emas; karakter berpaes ageng hitam-emas.'
	},
	{
		slug: 'suntiang-gadang',
		name: 'Suntiang Gadang',
		category: 'Adat — Minang',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FDF6EE', surface: '#FFFFFF', text: '#4A1420', accent: '#8C2B2E', muted: '#806257' },
		status: 'jadi',
		note: 'Suntiang bertingkat di mahkota cover & karakter; gonjong rumah gadang mengapit ornamennya.'
	},
	{
		slug: 'ulos-hangoluan',
		name: 'Ulos Hangoluan',
		category: 'Adat — Batak',
		variant: 'Cover lengkung gapura · gerak geser samping · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FAF5EC', surface: '#FFFFFF', text: '#2A2320', accent: '#7E2A20', muted: '#7C6A5C' },
		status: 'jadi',
		note: 'Pita zigzag tenun ulos sebagai ornamen; karakter bersalempang ulos. Geometris tegas, tanpa font script.'
	},
	{
		slug: 'mega-mendung',
		name: 'Mega Mendung',
		category: 'Adat — Cirebon',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#EFF5FA', surface: '#FFFFFF', text: '#1E3A4C', accent: '#2E6DA4', muted: '#587182' },
		status: 'jadi',
		note: 'Ombak awan mega mendung SVG berlapis tiga nada biru; karakter berbusana encim peranakan; jembatan adat–modern yang paling ringan.'
	},
	{
		slug: 'kamboja-bali',
		name: 'Kamboja Bali',
		category: 'Adat — Bali',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FDF8EF', surface: '#FFFFFF', text: '#2E2A1A', accent: '#96690F', muted: '#716A59' },
		status: 'jadi',
		note: 'Bunga kamboja & sulur patra Bali di ornamen cover; karakter bergelung kamboja & anteng.'
	},
	{
		slug: 'songket-palembang',
		name: 'Songket Palembang',
		category: 'Adat — Palembang',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FBF4EA', surface: '#FFFDF8', text: '#40222A', accent: '#8E2A3C', muted: '#80635B' },
		status: 'jadi',
		note: 'Marun-emas songket dengan bingkai lengkung lembut; ornamen tumpal & bunga tanjung songket; karakter bertanjak & bersalempang songket.'
	},
	{
		slug: 'pinto-aceh',
		name: 'Pinto Aceh',
		category: 'Adat — Aceh',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#F4F7F0', surface: '#FFFFFF', text: '#22331F', accent: '#1F6E43', muted: '#606C58' },
		status: 'jadi',
		note: 'Hijau-emas tenang, lengkung simetris; karakter berbusana muslim dengan peci & hijab draperi.'
	},
	{
		slug: 'tapis-lampung',
		name: 'Tapis Lampung',
		category: 'Adat — Lampung',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#F7F4EC', surface: '#FFFFFF', text: '#26221A', accent: '#3E4A7A', muted: '#716A5D' },
		status: 'jadi',
		note: 'Biru dongker tapis, varian belah geometris tegas; ornamen garis tapis & perahu jung; karakter bersabuk tapis & bersiger Lampung. Tanpa font script.'
	},
	{
		slug: 'sulam-melayu',
		name: 'Sulam Melayu',
		category: 'Adat — Melayu',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#F2F7F4', surface: '#FFFFFF', text: '#1F332C', accent: '#1E6E5C', muted: '#5D6D64' },
		status: 'jadi',
		note: 'Hijau sejuk Melayu dengan Cormorant yang anggun; karakter berbusana muslim.'
	},
	{
		slug: 'enggang-dayak',
		name: 'Enggang Dayak',
		category: 'Adat — Dayak',
		variant: 'Cover lengkung gapura · gerak denyut · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FAF6EF', surface: '#FFFFFF', text: '#26201C', accent: '#B03A2E', muted: '#77675A' },
		status: 'jadi',
		note: 'Merah-hitam Dayak yang tegas, varian belah geometris; ornamen tanduk enggang & batang garing; karakter berbulu enggang & kalung manik. Tipografi Jost tanpa script.'
	},
	{
		slug: 'ondel-betawi',
		name: 'Ondel Betawi',
		category: 'Adat — Betawi',
		variant: 'Cover lengkung gapura · gerak tersingkap diagonal · ornamen penuh · foto lengkung · tekstur motif',
		tokens: { bg: '#FFF8EC', surface: '#FFFFFF', text: '#33302A', accent: '#A84A12', muted: '#746A5D' },
		status: 'jadi',
		note: 'Oranye ceria Betawi, sudut serba bulat; ornamen kembang kelapa & gigi balang; karakter bermahkota Betawi & rantai emas. Nuansa Semarak untuk pesta yang hidup.'
	},
	{
		slug: 'sekar-arum',
		name: 'Sekar Arum',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FBF8F1', surface: '#FFFFFF', text: '#2F3A2E', accent: '#527A34', muted: '#646E5D' },
		status: 'jadi',
		note: 'Rangkaian bunga garis hijau segar; karakter berbusana muslim.'
	},
	{
		slug: 'melati-putih',
		name: 'Melati Putih',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FAFAF6', surface: '#FFFFFF', text: '#2C332A', accent: '#47744A', muted: '#646E5F' },
		status: 'jadi',
		note: 'Putih bersih, lengkung lembut, hijau melati; karakter berbusana muslim.'
	},
	{
		slug: 'anggrek-bulan',
		name: 'Anggrek Bulan',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FAF5FA', surface: '#FFFFFF', text: '#382A3C', accent: '#7E4A8C', muted: '#7A687C' },
		status: 'jadi',
		note: 'Ungu anggrek yang lembut di latar nyaris putih; Playfair anggun, ornamen hemat.'
	},
	{
		slug: 'mawar-gading',
		name: 'Mawar Gading',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FBF4F1', surface: '#FFFFFF', text: '#402E2E', accent: '#A34A5E', muted: '#806A66' },
		status: 'jadi',
		note: 'Merah muda gading romantis; karakter berbusana klasik Eropa dengan renda & veil.'
	},
	{
		slug: 'teratai-danau',
		name: 'Teratai Danau',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#F4F8F5', surface: '#FFFFFF', text: '#24382F', accent: '#3E7A5E', muted: '#5E6D63' },
		status: 'jadi',
		note: 'Hijau danau yang teduh; Cormorant ringan, suasana Hening.'
	},
	{
		slug: 'kamelia-putih',
		name: 'Kamelia Putih',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FAF7F4', surface: '#FFFFFF', text: '#33302C', accent: '#9E3B3B', muted: '#756B60' },
		status: 'jadi',
		note: 'Kamelia merah-putih dalam bingkai lengkung; karakter klasik Eropa, teks Lora.'
	},
	{
		slug: 'flamboyan',
		name: 'Flamboyan',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FDF6EC', surface: '#FFFFFF', text: '#3A2A1E', accent: '#A84A1A', muted: '#7B6655' },
		status: 'jadi',
		note: 'Oranye flamboyan yang hangat; sudut bulat, suasana Semarak.'
	},
	{
		slug: 'bugenvil',
		name: 'Bugenvil',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FBF4F6', surface: '#FFFFFF', text: '#3C2430', accent: '#A62B5E', muted: '#86626E' },
		status: 'jadi',
		note: 'Magenta bugenvil berani di latar merah muda pucat; untuk pesta taman yang hidup.'
	},
	{
		slug: 'dahlia-merah',
		name: 'Dahlia Merah',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#F9F1EE', surface: '#FFFFFF', text: '#3A2027', accent: '#8E2F42', muted: '#7E625F' },
		status: 'jadi',
		note: 'Merah dahlia yang dalam; Playfair tegas di latar krem mawar.'
	},
	{
		slug: 'lavender-pagi',
		name: 'Lavender Pagi',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#F5F4FA', surface: '#FFFFFF', text: '#322E44', accent: '#5E548E', muted: '#6D6882' },
		status: 'jadi',
		note: 'Ungu lavender pagi yang sejuk; Cormorant halus, suasana Hening.'
	},
	{
		slug: 'sakura-senja',
		name: 'Sakura Senja',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FBF3F2', surface: '#FFFFFF', text: '#3E2A2C', accent: '#AE5468', muted: '#806664' },
		status: 'jadi',
		note: 'Merah muda sakura senja; lembut & romantis dengan Fraunces.'
	},
	{
		slug: 'alamanda',
		name: 'Alamanda',
		category: 'Floral',
		variant: 'Cover foto penuh · gerak kelopak · ornamen di kepala section · ritme selang',
		tokens: { bg: '#FCF7E8', surface: '#FFFFFF', text: '#38301C', accent: '#87630C', muted: '#7A6E4E' },
		status: 'jadi',
		note: 'Kuning alamanda cerah, lengkung serba bulat; Semarak tapi tetap anggun.'
	},
	{
		slug: 'kala-rindu',
		name: 'Kala Rindu',
		category: 'Klasik',
		variant: 'Cover lengkung letterpress · gerak tirai · pembagi ornamen · bingkai ganda · tekstur kertas',
		tokens: { bg: '#F7EFDF', surface: '#FFFBEF', text: '#3E2E1C', accent: '#7A4A2B', muted: '#74644F' },
		status: 'jadi',
		note: 'Bingkai lengkung kertas gading; rasa undangan cetak lama, karakter klasik Eropa.'
	},
	{
		slug: 'puspa-kirana',
		name: 'Puspa Kirana',
		category: 'Klasik',
		variant: 'Cover lengkung letterpress · gerak tirai · pembagi ornamen · bingkai ganda · tekstur kertas',
		tokens: { bg: '#F9EFEA', surface: '#FFF9F4', text: '#46222A', accent: '#93394E', muted: '#85655F' },
		status: 'jadi',
		note: 'Merah muda megah tanpa gelap; karakter berbusana klasik Eropa.'
	},
	{
		slug: 'surat-gading',
		name: 'Surat Gading',
		category: 'Klasik',
		variant: 'Tema metafora surat: cover amplop bersegel lilin · ritual segel pecah & surat terangkat · gerak tirai · bingkai ganda · tekstur kertas',
		tokens: { bg: '#FAF6EC', surface: '#FFFFFF', text: '#37332A', accent: '#6E5A2E', muted: '#756D5C' },
		status: 'jadi',
		note: 'Undangan sebagai surat kertas gading: amplop bersegel lilin bermonogram mempelai — segelnya pecah dan suratnya terangkat keluar saat dibuka.'
	},
	{
		slug: 'senja-kota',
		name: 'Senja Kota',
		category: 'Modern',
		variant: 'Tema metafora paspor: sampul paspor di panel cover · ritual stempel tanggal masuk · kisah sebagai itinerari · gerak geser tegas · foto kotak',
		tokens: { bg: '#F6F1E7', surface: '#FFFFFF', text: '#23211C', accent: '#9A4E14', muted: '#6D6858' },
		status: 'jadi',
		note: 'Undangan sebagai paspor perjalanan: sampul beremblem di cover, stempel tanggal acara menghantam masuk saat dibuka, kisah tampil sebagai itinerari.'
	},
	{
		slug: 'ruang-hening',
		name: 'Ruang Hening',
		category: 'Minimal',
		variant: 'Cover belah dua panel · gerak geser tegas · huruf editorial · foto kotak · ritme panel',
		tokens: { bg: '#F7F7F4', surface: '#FFFFFF', text: '#26282A', accent: '#3E4A44', muted: '#666A6D' },
		status: 'jadi',
		note: 'Satu garis aksen + tipografi besar; tanpa ornamen sama sekali — minimal & hening.'
	},
	{
		slug: 'larut-malam',
		name: 'Larut Malam',
		category: 'Moody',
		variant: 'Cover sinematik gelap · gerak geser tegas · huruf editorial · ritme panel',
		tokens: { bg: '#1E2A26', surface: '#2A3833', text: '#FAF6EF', accent: '#C6A15B', muted: '#B9AFA2' },
		status: 'jadi',
		note: 'Gelap pinus dengan emas sampanye; elegan untuk resepsi malam.'
	},
	{
		slug: 'teras-kaca',
		name: 'Teras Kaca',
		category: 'Modern',
		variant: 'Cover foto penuh · gerak geser tegas · huruf editorial · foto kotak · ritme panel',
		tokens: { bg: '#F2F7F7', surface: '#FFFFFF', text: '#1F3233', accent: '#1F6E6A', muted: '#586B6A' },
		status: 'jadi',
		note: 'Teal kaca yang bersih & arsitektural; sudut tajam, tipografi Jost.'
	},
	{
		slug: 'nur-cahaya',
		name: 'Nur Cahaya',
		category: 'Spiritual',
		variant: 'Cover lengkung mihrab · gerak hening · ornamen di kepala section · huruf mungil · tekstur motif',
		tokens: { bg: '#F5F7F1', surface: '#FFFFFF', text: '#26332A', accent: '#2E6B30', muted: '#636F5B' },
		status: 'jadi',
		note: 'Hijau sejuk & lengkung lembut; karakter berbusana muslim, suasana Hening.'
	},
	{
		slug: 'damai-sejahtera',
		name: 'Damai Sejahtera',
		category: 'Spiritual',
		variant: 'Cover lengkung mihrab · gerak hening · ornamen di kepala section · huruf mungil · tekstur motif',
		tokens: { bg: '#F4F7FA', surface: '#FFFFFF', text: '#2A3440', accent: '#3D6391', muted: '#606F80' },
		status: 'jadi',
		note: 'Biru langit teduh, sudut serba bulat; Fraunces & Lora yang damai.'
	},
	{
		slug: 'taman-syukur',
		name: 'Taman Syukur',
		category: 'Spiritual',
		variant: 'Cover lengkung mihrab · gerak hening · ornamen di kepala section · huruf mungil · tekstur motif',
		tokens: { bg: '#F1F6EF', surface: '#FFFFFF', text: '#22331F', accent: '#1E5B3F', muted: '#5E6C57' },
		status: 'jadi',
		note: 'Hijau taman subur, lengkung serba bulat; karakter berbusana muslim.'
	},
	{
		slug: 'djakarta-tempo',
		name: 'Djakarta Tempo',
		category: 'Retro',
		variant: 'Cover belah dua panel · gerak putar · foto polaroid · tekstur kertas · huruf editorial',
		tokens: { bg: '#F7EEDD', surface: '#FFF9EC', text: '#33261A', accent: '#B4551D', muted: '#75624C' },
		status: 'jadi',
		note: 'Poster tempo dulu: varian belah tegas, oranye bakar, rasa ejaan lama.'
	},
	{
		slug: 'piringan-hitam',
		name: 'Piringan Hitam',
		category: 'Moody',
		variant: 'Tema metafora vinyl: cover cakram berputar & ritual jarum turun · kisah sebagai tracklist · kartu acara sebagai tiket · gerak putar · tekstur kertas',
		tokens: { bg: '#1E2A26', surface: '#2A3833', text: '#FAF6EF', accent: '#D97E2B', muted: '#B9AFA2' },
		status: 'jadi',
		note: 'Undangan sebagai album vinyl: cakram berputar pelan di cover dan tombolnya menurunkan jarum untuk memutarnya; kisah tampil sebagai tracklist, acara sebagai tiket.'
	},
	{
		slug: 'mei-hua',
		name: 'Mei Hua',
		category: 'Seasonal',
		variant: 'Cover foto penuh · gerak kelopak · ornamen penuh · ritme selang',
		tokens: { bg: '#FBF2EA', surface: '#FFFFFF', text: '#40231C', accent: '#B02A20', muted: '#86655A' },
		status: 'jadi',
		note: 'Merah keberuntungan & krem hangat; Fraunces meriah untuk momen Imlek.'
	},
	{
		slug: 'fitri-kembali',
		name: 'Fitri Kembali',
		category: 'Seasonal',
		variant: 'Cover lengkung · gerak kelopak · ornamen penuh · ritme selang',
		tokens: { bg: '#F0F6F0', surface: '#FFFFFF', text: '#1F3325', accent: '#1E6B45', muted: '#5C6C58' },
		status: 'jadi',
		note: 'Hijau fitri yang sejuk untuk momen Lebaran; karakter berbusana muslim.'
	},
	{
		slug: 'lukis-senja',
		name: 'Lukis Senja',
		category: 'Brush',
		variant: 'Cover belah dua panel · gerak geser samping · pembagi ornamen · foto polaroid · tekstur kertas',
		tokens: { bg: '#FBF5EE', surface: '#FFFFFF', text: '#3A2C28', accent: '#A85634', muted: '#7C6858' },
		status: 'jadi',
		note: 'Terakota senja & krem puitis; Cormorant ringan untuk tema seni.'
	},
];

export const THEME_CATEGORIES = ['Adat', 'Floral', 'Modern', 'Klasik', 'Spiritual', 'Minimal', 'Moody', 'Retro', 'Seasonal', 'Brush'];

export type Feature = {
	title: string;
	desc: string;
	status: 'jadi' | 'segera';
	statusLabel: string;
};
export const FEATURES: Feature[] = [
	{
		title: 'RSVP & ucapan anti-duplikat',
		desc: 'Tamu isi RSVP dua kali dengan nama yang sama? Tetap satu entri — dan tamu bisa mengedit jawabannya sendiri.',
		status: 'jadi',
		statusLabel: 'Sudah jadi'
	},
	{
		title: 'Amplop digital',
		desc: 'Uang langsung masuk ke rekening atau e-wallet mempelai. Kami tidak memotong apa pun.',
		status: 'jadi',
		statusLabel: 'Sudah jadi'
	},
	{
		title: 'Link personal per tamu',
		desc: 'Setiap tamu dapat tautan sendiri dengan namanya di cover. Bukan sekadar ?to=Nama — pakai token aman.',
		status: 'jadi',
		statusLabel: 'Sudah jadi'
	},
	{
		title: 'Galeri foto & video, musik latar',
		desc: 'Galeri sampai 50–100 foto (tanpa batas wajar di Tingkat 3), video di Tingkat 2 ke atas, musik mulai setelah tamu membuka undangan.',
		status: 'jadi',
		statusLabel: 'Sudah jadi'
	},
	{
		title: 'Multi-acara, Maps & Calendar',
		desc: 'Akad, resepsi, ngunduh — masing-masing dengan tanggal, tempat, petunjuk arah, dan tombol simpan tanggal.',
		status: 'jadi',
		statusLabel: 'Sudah jadi'
	},
	{
		title: 'QR check-in di venue',
		desc: 'QR per tamu, dipindai dari kamera HP penerima tamu — tanpa aplikasi tambahan.',
		status: 'segera',
		statusLabel: 'Segera hadir'
	},
	{
		title: 'WA Blast otomatis',
		desc: 'Kirim undangan ke daftar tamu langsung dari dashboard, sesuai kuota paket. Template pesan sedang dalam proses persetujuan.',
		status: 'segera',
		statusLabel: 'Segera hadir'
	},
	{
		title: 'Dual bahasa ID/EN',
		desc: 'Undangan tampil dalam Bahasa Indonesia dan Inggris — untuk tamu dari luar negeri.',
		status: 'segera',
		statusLabel: 'Segera hadir'
	},
	{
		title: 'Live streaming (section embed)',
		desc: 'Sematkan siaran YouTube Live di undangan untuk keluarga yang tidak bisa hadir.',
		status: 'segera',
		statusLabel: 'Segera hadir'
	}
];

export type Faq = { q: string; a: string };
export const FAQS: Faq[] = [
	{
		q: 'Bagaimana cara mulai? Apakah harus bayar dulu?',
		a: 'Tidak. Daftar dengan email atau nomor WhatsApp, lalu kamu bisa merakit undangan lengkap dalam mode draft — pilih tema, isi data, atur section. Bayar hanya saat kamu mau menerbitkan (publish) undangan.'
	},
	{
		q: 'Pembayarannya pakai apa?',
		a: 'Kami memakai Duitku: QRIS, virtual account bank (BCA, Mandiri, BRI, Permata, CIMB Niaga, Maybank, Artha Graha), e-wallet (OVO, DANA, ShopeePay, LinkAja), retail (Indomaret, Alfamart), dan kartu kredit/debit. Status bayar kami pastikan lewat pengecekan ulang ke Duitku, bukan sekadar dari halaman kembali.'
	},
	{
		q: 'Berapa lama undangan saya aktif?',
		a: 'Tingkat 1 dan 2 aktif 12 bulan sejak diterbitkan; Tingkat 3 aktif selamanya. Masa aktif bisa diperpanjang 12 bulan dengan Rp 49.000 (Tingkat 1/2). Undangan yang sudah tidak aktif tidak hilang — datanya tetap tersimpan di dashboard dan bisa diperpanjang.'
	},
	{
		q: 'Apakah saya bisa ganti tema setelah undangan terbit?',
		a: 'Bisa, kapan saja. Ganti tema tidak menghapus isi — data mempelai, acara, galeri, dan RSVP tetap utuh. Terbitkan ulang dan tampilan baru langsung tayang.'
	},
	{
		q: 'Bagaimana dengan subdomain undangan saya?',
		a: 'Setiap undangan mendapat subdomain nama.platform.id yang bisa kamu pilih sendiri. Ganti subdomain bisa dilakukan sendiri dari dashboard, gratis 3×. Domain custom tersedia di Tingkat 3, atau sebagai add-on Rp 75.000/tahun di tingkat lain.'
	},
	{
		q: 'Bagaimana kebijakan refund?',
		a: 'Bila terjadi kendala — misalnya pembayaran terpotong tapi undangan tidak aktif — hubungi CS kami lewat WhatsApp. Pengembalian dana diproses manual oleh admin dan tercatat. Kami tidak pernah mengaktifkan undangan secara diam-diam tanpa bukti bayar yang sah.'
	},
	{
		q: 'Apakah data tamu saya aman?',
		a: 'Daftar tamu hanya bisa dilihat pemilik undangan. Link personal tamu memakai token acak, bukan nama polos di URL. Nomor rekening hanya tampil ke tamu yang membuka undanganmu, dan tidak pernah muncul di halaman publik lain.'
	},
	{
		q: 'Saya gaptek — apakah ada yang bisa membantu merakitkan?',
		a: 'Ada. Add-on "Dibuatkan Admin" (Rp 149.000): tim kami yang merakitkan undanganmu dari data yang kamu kirim. Kamu tinggal periksa dan minta revisi. Ada juga add-on Desain Kustom (Rp 599.000) bila kamu mau desain yang dibuat khusus.'
	}
];

export function formatRp(n: number): string {
	return 'Rp ' + n.toLocaleString('id-ID');
}
