// Smoke test runtime panel WA Blast + QR Check-in (jsdom, tanpa browser).
// Login akun QA editor, buka /tamu, klik tab "WA Blast" lalu "QR Check-in",
// pastikan panel ter-render tanpa error JS.
// Prasyarat: `npm run build` sudah jalan; preview di 127.0.0.1:4173 hidup;
// API di 127.0.0.1:18080 hidup.
import pkg from 'jsdom';
import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __dirname = dirname(fileURLToPath(import.meta.url));
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';
const EMAIL = 'editor-qa@contoh.id';
const PASSWORD = 'Kopi-Manis-2026!';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function loginCookie() {
	const doLogin = () =>
		fetch(`${BASE}/v1/auth/login`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ email: EMAIL, password: PASSWORD })
		});
	const res = await doLogin();
	if (!res.ok) throw new Error(`login gagal: ${res.status}`);
	return (res.headers.get('set-cookie') ?? '').split(';')[0];
}

const cookie = await loginCookie();
console.log('cookie sesi didapat:', cookie.slice(0, 40) + '…');

const assets = readdirSync(join(DASH, 'dist', 'assets')).filter((f) => /^index-.*\.js$/.test(f));
if (assets.length !== 1) throw new Error(`bundle tidak unik: ${assets.join(', ')}`);

const dom = new JSDOM(`<!doctype html><html><head></head><body><div id="app"></div></body></html>`, {
	url: BASE + '/#/tamu',
	pretendToBeVisual: true
});
const { window } = dom;
for (const key of Object.getOwnPropertyNames(window)) {
	if (key === 'window') continue;
	try {
		if (typeof globalThis[key] === 'undefined') {
			Object.defineProperty(globalThis, key, { value: window[key], configurable: true, writable: true });
		}
	} catch {
		/* abaikan */
	}
}
globalThis.window = window;

const nodeFetch = globalThis.fetch.bind(globalThis);
globalThis.fetch = (input, init = {}) => {
	const url = new URL(typeof input === 'string' ? input : input.url, BASE).toString();
	const headers = new Headers(init.headers ?? {});
	if (cookie) headers.set('Cookie', cookie);
	return nodeFetch(url, { ...init, headers });
};

const errors = [];
window.addEventListener('error', (e) => errors.push(String(e.message ?? e.error)));

await import('file://' + join(DASH, 'dist', 'assets', assets[0]));
await sleep(4000);

const text = () =>
	(window.document.body.textContent ?? '')
		.split('\n')
		.map((l) => l.trim())
		.filter(Boolean)
		.join('\n');

function clickTab(label) {
	const btns = [...window.document.querySelectorAll('button[role="tab"]')];
	const btn = btns.find((b) => b.textContent.trim() === label);
	if (!btn) throw new Error(`tab "${label}" tidak ditemukan`);
	btn.click();
}

const probes = [];
function check(cond, label) {
	probes.push({ ok: !!cond, label });
}

// --- Tab WA Blast ---
clickTab('WA Blast');
await sleep(3500);
let t = text();
check(t.includes('Kuota WA Blast'), 'Blast: judul kuota');
check(t.includes('pesan tersisa'), 'Blast: sisa kuota tampil');
check(t.includes('Perkiraan penerima'), 'Blast: estimasi penerima');
check(t.includes('Buat WA Blast'), 'Blast: komposer');
check(t.includes('Pratinjau'), 'Blast: pratinjau template');
check(t.includes('Riwayat Blast'), 'Blast: riwayat');
check(t.includes('Berhenti Kirim'), 'Blast: seksi opt-out');
console.log('===== TEKS BLAST (cuplikan) =====');
console.log(t.slice(0, 1500));

// --- Tab QR Check-in ---
clickTab('QR Check-in');
await sleep(3500);
t = text();
check(t.includes('Kehadiran'), 'QR: ringkasan kehadiran');
check(t.includes('sudah check-in'), 'QR: hitungan check-in');
check(t.includes('Check-in Manual'), 'QR: check-in manual');
check(t.includes('Kode QR Tamu'), 'QR: daftar QR tamu');
check(t.includes('Buat QR'), 'QR: tombol buat QR');
console.log('===== TEKS QR (cuplikan) =====');
console.log(t.slice(0, 1500));

console.log('===== ERROR JS =====');
console.log(errors.length ? errors.join('\n') : '(tidak ada)');
console.log('===== PROBE =====');
let fail = false;
for (const p of probes) {
	if (!p.ok) fail = true;
	console.log(`${p.ok ? 'OK  ' : 'GAGAL'} ${p.label}`);
}
if (errors.length || fail) process.exitCode = 2;
