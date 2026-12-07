// Data landing — SATU sumber kebenaran untuk harga, tema, fitur, dan FAQ.
//
// HARGA SEMENTARA (PRD-v2 §3): seluruh angka paket adalah keputusan sementara
// tim; harga final, nama paket final, dan masa aktif final diputuskan owner
// setelah development selesai. Jangan sajikan angka di sini sebagai "harga
// final" di materi apa pun.
// TEMA: hanya Arunika & Siger Emas yang benar-benar ada (seed migrasi 00009).
// Tema lain di bawah adalah nama dari design-direction §4.3, statusnya
// "dalam produksi" — JANGAN digambar/diklaim sudah jadi.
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
	// Token nyata dari seed migrasi 00009 (hanya untuk tema yang sudah ada).
	tokens?: { bg: string; surface: string; text: string; accent: string; muted: string };
	status: 'jadi' | 'produksi';
	note: string;
};

export const THEMES: Theme[] = [
	{
		slug: 'arunika',
		name: 'Arunika',
		category: 'Modern',
		variant: 'Penuh',
		tokens: { bg: '#FBF7F0', surface: '#FFFFFF', text: '#24382E', accent: '#C6A15B', muted: '#7A6F63' },
		status: 'jadi',
		note: 'Garis matahari terbit tipis; display tegas, tanpa font script. Tema modern paling bersahabat.'
	},
	{
		slug: 'siger-emas',
		name: 'Siger Emas',
		category: 'Adat — Sunda',
		variant: 'Lengkung',
		tokens: { bg: '#FBF3EC', surface: '#FFF9F2', text: '#3B2413', accent: '#7A4A2B', muted: '#8A6B4F' },
		status: 'jadi',
		note: 'Siger 7 kembang goyang, ronce melati, karakter pasangan bersiger SVG — tema jangkar kami.'
	},
	{ slug: 'senja-kota', name: 'Senja Kota', category: 'Modern', variant: 'Belah', status: 'produksi', note: 'Grid kota abstrak; untuk pasangan urban, banyak ruang kosong.' },
	{ slug: 'kala-rindu', name: 'Kala Rindu', category: 'Klasik', variant: 'Lengkung', status: 'produksi', note: 'Bingkai lengkung dobel; rasa undangan cetak lama.' },
	{ slug: 'puspa-kirana', name: 'Puspa Kirana', category: 'Klasik', variant: 'Lengkung', status: 'produksi', note: 'Ornamen bunga ukir garis; megah tapi tidak gelap.' },
	{ slug: 'paes-ageng', name: 'Paes Ageng', category: 'Adat — Jawa', variant: 'Lengkung', status: 'produksi', note: 'Ornamen paes & ukiran keraton garis emas; cover gelap anggun.' },
	{ slug: 'suntiang-gadang', name: 'Suntiang Gadang', category: 'Adat — Minang', variant: 'Penuh', status: 'produksi', note: 'Mahkota suntiang bertingkat; gonjong rumah gadang sebagai pembagi.' },
	{ slug: 'ulos-hangoluan', name: 'Ulos Hangoluan', category: 'Adat — Batak', variant: 'Belah', status: 'produksi', note: 'Motif garis ulos sebagai border & pembagi.' },
	{ slug: 'mega-mendung', name: 'Mega Mendung', category: 'Adat — Cirebon', variant: 'Penuh', status: 'produksi', note: 'Ombak awan mega mendung SVG berlapis.' },
	{ slug: 'sekar-arum', name: 'Sekar Arum', category: 'Floral', variant: 'Penuh', status: 'produksi', note: 'Rangkaian bunga garis + titik air; ringan.' },
	{ slug: 'melati-putih', name: 'Melati Putih', category: 'Floral', variant: 'Lengkung', status: 'produksi', note: 'Ronce melati vertikal; Islami-netral.' },
	{ slug: 'ruang-hening', name: 'Ruang Hening', category: 'Minimal + Moody', variant: 'Belah/Gelap', status: 'produksi', note: 'Satu tema dua token: terang & gelap.' }
];

export const THEME_CATEGORIES = ['Modern', 'Klasik', 'Adat', 'Floral', 'Minimal', 'Moody'];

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
