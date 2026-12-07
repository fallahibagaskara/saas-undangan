// Smoke test runtime Panel Admin tanpa browser: jsdom + import ESM bundle.
// Mode: `node scripts/smoke-admin.mjs guest`     -> /admin tamu -> login.
//       `node scripts/smoke-admin.mjs customer` -> customer biasa -> /admin
//         ditolak guard, kembali ke Beranda.
//       `node scripts/smoke-admin.mjs gate`     -> admin login tapi sesi belum
//         2FA -> gerbang "Verifikasi 2FA" tampil.
//       `node scripts/smoke-admin.mjs admin`    -> admin selesaikan 2FA lalu
//         /admin tampil: statistik + 4 tab + daftar pengguna.
// Prasyarat: `npm run build` sudah jalan; API di 127.0.0.1:18080 hidup;
// /tmp/admin-smoke.json ada (dibuat admin_smoke_setup.py — akun
// admin-smoke@contoh.id, secret TOTP + cookie sesi belum terverifikasi).
import pkg from 'jsdom';
import { createHmac } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __dirname = dirname(fileURLToPath(import.meta.url));
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';
const MODE = process.argv[2] ?? 'admin';
const ROUTE = '/admin';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// TOTP RFC 6238 (SHA-1, 30 detik, 6 digit) — cukup untuk smoke test.
function base32Decode(s) {
	const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
	let bits = 0;
	let value = 0;
	const bytes = [];
	for (const ch of s.replace(/=+$/, '').toUpperCase()) {
		const idx = alphabet.indexOf(ch);
		if (idx === -1) throw new Error('karakter base32 tidak valid');
		value = (value << 5) | idx;
		bits += 5;
		if (bits >= 8) {
			bits -= 8;
			bytes.push((value >> bits) & 0xff);
		}
	}
	return Buffer.from(bytes);
}

function totp(secret) {
	const key = base32Decode(secret);
	const counter = BigInt(Math.floor(Date.now() / 1000 / 30));
	const msg = Buffer.alloc(8);
	msg.writeBigUInt64BE(counter);
	const h = createHmac('sha1', key).update(msg).digest();
	const o = h[h.length - 1] & 0x0f;
	const code = ((h.readUInt32BE(o) & 0x7fffffff) % 1000000).toString().padStart(6, '0');
	return code;
}

async function loginCookie(email, password) {
	const res = await fetch(`${BASE}/v1/auth/login`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ email, password })
	});
	if (!res.ok) throw new Error(`login gagal: ${res.status}`);
	const raw = res.headers.get('set-cookie') ?? '';
	return raw.split(';')[0];
}

let cookie = '';
if (MODE === 'customer') {
	cookie = await loginCookie('dashboard-qa@contoh.id', 'Kopi-Manis-2026!');
} else if (MODE === 'gate' || MODE === 'admin' || MODE === 'admin-tabs' || MODE === 'admin-detail') {
	const saved = JSON.parse(readFileSync('/tmp/admin-smoke.json', 'utf8'));
	cookie = saved.cookie;
	if (MODE === 'admin' || MODE === 'admin-tabs' || MODE === 'admin-detail') {
		// Selesaikan setup 2FA untuk sesi ini (sekali — setup belum terverifikasi).
		const res = await fetch(`${BASE}/v1/auth/totp/verify-setup`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json', Cookie: cookie },
			body: JSON.stringify({ code: totp(saved.secret) })
		});
		if (res.status === 409) {
			// TOTP sudah aktif dari run sebelumnya — sesi ini sudah terverifikasi.
			console.log('2FA sudah aktif (run sebelumnya); sesi dianggap terverifikasi.');
		} else if (!res.ok) {
			throw new Error(`verify-setup gagal: ${res.status} ${await res.text()}`);
		} else {
			console.log('2FA sesi smoke terverifikasi.');
		}
	}
}

const assets = readdirSync(join(DASH, 'dist', 'assets')).filter((f) => /^index-.*\.js$/.test(f));
if (assets.length !== 1) throw new Error(`bundle tidak unik: ${assets.join(', ')}`);
const bundlePath = join(DASH, 'dist', 'assets', assets[0]);
console.log('bundle:', assets[0]);

const dom = new JSDOM(`<!doctype html><html><head></head><body><div id="app"></div></body></html>`, {
	url: BASE + '/#' + ROUTE,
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
		/* abaikan properti yang tidak bisa disalin */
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

await import('file://' + bundlePath);
await sleep(5000);

// Mode admin-tabs: klik tiap tab lalu periksa isinya (interaktif, bukan
// sekadar render awal). Teks tiap tab ditangkap sesaat setelah diklik.
const tabSnapshots = {};
if (MODE === 'admin-tabs' || MODE === 'admin-detail') {
	const bodyText = () =>
		(window.document.body.textContent ?? '')
			.split('\n')
			.map((l) => l.trim())
			.filter(Boolean)
			.join('\n');
	const clickTab = async (label) => {
		const btns = [...window.document.querySelectorAll('button[role="tab"]')];
		const btn = btns.find((b) => b.textContent.trim() === label);
		if (!btn) throw new Error(`tab tidak ditemukan: ${label}`);
		btn.click();
		await sleep(2500);
		tabSnapshots[label] = bodyText();
	};
	if (MODE === 'admin-detail') {
		// Klik tombol Detail pada baris editor-qa (punya order refunded +
		// undangan suspended dari alur QA API). Jangan pindah tab setelahnya.
		const rows = [...window.document.querySelectorAll('table tbody tr')];
		const row = rows.find((r) => r.textContent.includes('editor-qa@contoh.id'));
		if (!row) throw new Error('baris editor-qa tidak ditemukan');
		row.querySelector('button').click();
		await sleep(3000);
		tabSnapshots['Detail'] = bodyText();
	}
	if (MODE !== 'admin-detail') {
		await clickTab('Pengajuan');
	// Pengajuan refund QA sudah dieksekusi — ubah filter ke "Semua" agar
	// terlihat di daftar.
	const sel = window.document.querySelector('#admin-action-status');
	if (sel) {
		sel.value = '';
		sel.dispatchEvent(new window.Event('change', { bubbles: true }));
		await sleep(2500);
		tabSnapshots['Pengajuan'] = bodyText();
	}
	await clickTab('Audit Log');
	await clickTab('Keamanan');
	}
}

const text = (window.document.body.textContent ?? '')
	.split('\n')
	.map((l) => l.trim())
	.filter(Boolean)
	.join('\n');
console.log('===== TEKS RENDER =====');
console.log(text.slice(0, 2500));
console.log('===== ERROR JS =====');
console.log(errors.length ? errors.join('\n') : '(tidak ada)');
console.log('===== PROBE =====');
let probes;
if (MODE === 'guest') {
	probes = ['Selamat datang kembali', 'Lupa password'];
} else if (MODE === 'customer') {
	// Guard mengarahkan ke Beranda.
	probes = ['Halo, QA Dashboard', 'Persiapan undanganmu'];
} else if (MODE === 'gate') {
	// Sesi smoke: setup TOTP sudah dimulai tapi belum diaktivasi, jadi gerbang
	// menampilkan alur setup (bukan verifikasi langkah kedua).
	probes = ['Aktifkan 2FA (TOTP)', 'Mulai setup 2FA'];
} else if (MODE === 'admin-tabs') {
	probes = ['Autentikasi dua faktor (TOTP)', 'Aktif', 'Sisa kode pemulihan'];
} else if (MODE === 'admin-detail') {
	// Detail editor-qa: order SU-QA-EDITOR-1 refunded + undangan suspended.
	probes = ['Detail — QA Editor', 'SU-QA-EDITOR-1', 'Dikembalikan', 'sela-dimas-qa2'];
} else {
	probes = [
		'Panel Admin',
		'Pengguna',
		'Order lunas',
		'Undangan terbit',
		'Pengajuan',
		'Audit Log',
		'Keamanan',
		'Menampilkan',
		'admin-smoke@contoh.id'
	];
}
let fail = false;
for (const p of probes) {
	const ok = text.includes(p);
	if (!ok) fail = true;
	console.log(`${ok ? 'OK  ' : 'GAGAL'} ${p}`);
}
if (MODE === 'admin-tabs') {
	// Probe isi tab Pengajuan & Audit Log dari snapshot masing-masing.
	const tabProbes = {
		Pengajuan: ['Refund', 'executed', 'Menampilkan'],
		'Audit Log': ['auth.totp.enabled', 'Menampilkan']
	};
	for (const [tab, ps] of Object.entries(tabProbes)) {
		for (const p of ps) {
			const ok = (tabSnapshots[tab] ?? '').includes(p);
			if (!ok) fail = true;
			console.log(`${ok ? 'OK  ' : 'GAGAL'} [${tab}] ${p}`);
		}
	}
}
if (errors.length || fail) process.exitCode = 2;
