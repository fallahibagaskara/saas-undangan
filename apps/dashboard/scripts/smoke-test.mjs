// Smoke test runtime SPA tanpa browser: jsdom + import ESM bundle di Node.
// (jsdom tidak menjalankan <script type="module">, jadi bundle di-import
// langsung setelah global DOM dipasang.)
// Mode: `node scripts/smoke-test.mjs guest`  -> halaman login harus tampil.
//       `node scripts/smoke-test.mjs authed` -> login dulu via API, lalu Beranda.
//       `node scripts/smoke-test.mjs editor [route]` -> login akun QA editor
//         (punya undangan terbit) lalu kunjungi route editor (/design,
//         /design/:id, /tamu).
// Prasyarat: `npm run build` sudah jalan; API di 127.0.0.1:18080 hidup.
// Akun QA: dashboard-qa@contoh.id (sprint fondasi), editor-qa@contoh.id
// (sprint editor — undangan sela-dimas-qa2, sudah terbit).
import pkg from 'jsdom';
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __dirname = dirname(fileURLToPath(import.meta.url));
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';
const MODE = process.argv[2] ?? 'guest';
const ROUTE = process.argv[3] ?? '/';
const EMAIL =
	MODE === 'editor' ? 'editor-qa@contoh.id' : 'dashboard-qa@contoh.id';
const PASSWORD = 'Kopi-Manis-2026!';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function loginCookie() {
	const doLogin = () =>
		fetch(`${BASE}/v1/auth/login`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ email: EMAIL, password: PASSWORD })
		});
	let res = await doLogin();
	if (res.status === 401) {
		await fetch(`${BASE}/v1/auth/register`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ email: EMAIL, password: PASSWORD, display_name: 'QA Dashboard' })
		});
		res = await doLogin();
	}
	if (!res.ok) throw new Error(`login gagal: ${res.status}`);
	// Set-Cookie mentah berisi atribut (Path, HttpOnly, …) — sebagai header
	// Cookie hanya pasangan nama=nilai yang boleh dikirim (API menolak sisanya).
	const raw = res.headers.get('set-cookie') ?? '';
	return raw.split(';')[0];
}

const cookie = MODE === 'guest' ? '' : await loginCookie();
if (MODE !== 'guest') console.log('cookie sesi didapat:', cookie.slice(0, 40) + '…');

// Cari bundle hasil build.
const assets = readdirSync(join(DASH, 'dist', 'assets')).filter((f) => /^index-.*\.js$/.test(f));
if (assets.length !== 1) throw new Error(`bundle tidak unik: ${assets.join(', ')}`);
const bundlePath = join(DASH, 'dist', 'assets', assets[0]);
console.log('bundle:', assets[0]);

const dom = new JSDOM(`<!doctype html><html><head></head><body><div id="app"></div></body></html>`, {
	url: BASE + '/#' + ROUTE,
	pretendToBeVisual: true
});
const { window } = dom;

// Pasang global DOM agar bundle ESM bisa jalan di Node: salin semua properti
// window yang belum ada di globalThis (Text, Comment, Node, dsb. dibutuhkan
// runtime Svelte). Beberapa global Node hanya-getter — pakai defineProperty.
for (const key of Object.getOwnPropertyNames(window)) {
	if (key === 'window') continue;
	try {
		if (typeof globalThis[key] === 'undefined') {
			Object.defineProperty(globalThis, key, {
				value: window[key],
				configurable: true,
				writable: true
			});
		}
	} catch {
		/* abaikan properti yang tidak bisa disalin */
	}
}
globalThis.window = window;

// fetch relatif -> absolut + bawa cookie sesi.
// PENTING: simpan fetch asli dulu — wrapper yang memanggil `fetch` akan
// memanggil dirinya sendiri (rekursi) bila tidak ditangkap.
const nodeFetch = globalThis.fetch.bind(globalThis);
globalThis.fetch = (input, init = {}) => {
	const url = new URL(typeof input === 'string' ? input : input.url, BASE).toString();
	const headers = new Headers(init.headers ?? {});
	if (cookie) headers.set('Cookie', cookie);
	return nodeFetch(url, { ...init, headers });
};

const errors = [];
window.addEventListener('error', (e) => errors.push(String(e.message ?? e.error)));

await import('file://' + bundlePath);
await sleep(4000);

const text = (window.document.body.textContent ?? '')
	.split('\n')
	.map((l) => l.trim())
	.filter(Boolean)
	.join('\n');
console.log('===== TEKS RENDER =====');
console.log(text.slice(0, 2200));
console.log('===== ERROR JS =====');
console.log(errors.length ? errors.join('\n') : '(tidak ada)');
console.log('===== PROBE =====');
let probes;
if (MODE === 'guest') {
	probes = ['Selamat datang kembali', 'Lupa password', 'Belum punya akun'];
} else if (MODE === 'editor' && ROUTE === '/design') {
	probes = ['Design', 'Sela & Dimas', 'Buka editor', 'Terbit'];
} else if (MODE === 'editor' && ROUTE.startsWith('/design/')) {
	probes = ['Data', 'Section', 'Tamu', 'Media', 'Terbitkan', 'Pratinjau', 'Mempelai', 'Sela'];
} else if (MODE === 'editor' && ROUTE === '/tamu') {
	probes = ['Tamu', 'Keluarga Besar Hartono', 'RSVP', 'Ucapan', 'WA Blast', 'QR Check-in'];
} else if (ROUTE === '/paket') {
	// Harga memakai Intl.NumberFormat: spasi setelah "Rp" adalah NBSP (U+00A0),
	// bukan spasi biasa — probe harus memakai NBSP yang sama.
	probes = ['Paket & Pesanan', 'Tingkat 1', 'Rp 149.000', '25 pesan WA Blast', 'Riwayat pesanan', 'Belum ada pesanan'];
} else {
	probes = ['Halo, QA Dashboard', 'Persiapan undanganmu', 'Belum ada paket aktif', 'Segera hadir'];
}
let fail = false;
for (const p of probes) {
	const ok = text.includes(p);
	if (!ok) fail = true;
	console.log(`${ok ? 'OK  ' : 'GAGAL'} ${p}`);
}
if (errors.length || fail) process.exitCode = 2;
