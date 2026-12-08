// Smoke test jsdom untuk grup "Atur Tampilan" Fase A di editor
// (design/editor-evolution.md §3) — TANPA API hidup: fetch di-mock penuh
// dengan data uji tetap, dan payload PUT /sections ditangkap untuk
// dibuktikan isinya. Pola harness sama dengan smoke-test.mjs (jsdom +
// import bundle hasil build); bedanya di sini tidak ada prasyarat server.
//
// Yang dibuktikan:
//  1. Grup "Atur Tampilan" tampil di section berjudul (Mempelai) lengkap
//     dengan select enum + isian eyebrow/heading (maxlength 40/80).
//  2. Chip warna aksen HANYA menawarkan swatch yang didefinisikan tema uji
//     (tema uji hanya mendefinisikan "sogan" — chip "Aksen"/"Redup" tidak
//     boleh tampil sebagai pilihan).
//  3. Mengubah tampilan lalu Simpan mengirim payload yang benar:
//     config.display.{align,accent} + config.heading + config.eyebrow.
//  4. "Atur ulang tampilan" + Simpan membersihkan display/eyebrow/heading.
//  5. Duplikat menambah section sejenis; Urungkan mengembalikannya.
//
// Prasyarat: `npm run build` sudah jalan. Jalankan: node scripts/smoke-display.mjs
import pkg from 'jsdom';
import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __dirname = dirname(fileURLToPath(import.meta.url));
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';
const INV = 'inv-display-uji';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function until(fn, timeout = 12000, step = 150) {
	const start = Date.now();
	for (;;) {
		const v = fn();
		if (v) return v;
		if (Date.now() - start > timeout) return null;
		await sleep(step);
	}
}

// ---- Data uji + mock API ----
const THEME_TOKENS = {
	colors: { bg: '#FAF6EF', surface: '#FFFFFF', text: '#26221C', accent: '#C6A15B', accentText: '#7A5A1E' },
	// SENGAJA hanya "sogan": aksen & redup TIDAK didefinisikan tema ini.
	swatches: { sogan: '#7A4A2B' }
};
let serverSections = [
	{ id: 's0', type: 'cover', variant: 'default', position: 0, enabled: true, config: { latar: 'ornamen', showCountdown: true } },
	{ id: 's1', type: 'couple', variant: 'default', position: 1, enabled: true, config: { layout: 'potret', showParents: true } }
];
const putPayloads = [];

function json(body, status = 200) {
	return new Response(JSON.stringify(body), {
		status,
		headers: { 'Content-Type': 'application/json' }
	});
}

async function mockFetch(input, init = {}) {
	const url = new URL(typeof input === 'string' ? input : input.url, BASE);
	const path = url.pathname;
	const method = (init.method ?? 'GET').toUpperCase();
	if (path === '/v1/me') {
		return json({ id: 'u1', display_name: 'QA Tampilan', email: 'qa@contoh.id', role: 'customer' });
	}
	if (path === '/v1/themes') {
		return json({
			items: [
				{ id: 't1', slug: 'arunika', name: 'Arunika', category: 'modern', tokens: THEME_TOKENS, is_premium: false, sort_order: 1 }
			]
		});
	}
	if (path === '/v1/orders') return json({ orders: [], total: 0 });
	if (path === `/v1/invitations/${INV}`) {
		return json({ id: INV, title: 'Uji Tampilan', slug: 'uji-tampilan', status: 'draft', current_version: 0, published_at: null });
	}
	if (path === `/v1/invitations/${INV}/data`) {
		return json({ themeSlug: 'arunika', brideName: 'Sela', groomName: 'Dimas' });
	}
	if (path === `/v1/invitations/${INV}/sections` && method === 'GET') {
		return json({ items: serverSections });
	}
	if (path === `/v1/invitations/${INV}/sections` && method === 'PUT') {
		const body = JSON.parse(init.body);
		putPayloads.push(body);
		serverSections = body.sections.map((s, i) => ({ id: `srv-${i}`, position: i, ...s }));
		return json({ items: serverSections });
	}
	if (path === `/v1/invitations/${INV}/versions`) return json({ items: [] });
	if (path === `/v1/invitations/${INV}/variants`) return json({ items: [], total: 0 });
	if (path === `/v1/invitations/${INV}/preview` && method === 'POST') {
		return json({ html: '<!doctype html><p>pratinjau uji</p>', html_size: 32 });
	}
	return json({ detail: `mock: tidak dikenal ${method} ${path}` }, 404);
}

// ---- Pasang DOM + global (pola smoke-test.mjs) ----
const assets = readdirSync(join(DASH, 'dist', 'assets')).filter((f) => /^index-.*\.js$/.test(f));
if (assets.length !== 1) throw new Error(`bundle tidak unik: ${assets.join(', ')}`);
const bundlePath = join(DASH, 'dist', 'assets', assets[0]);
console.log('bundle:', assets[0]);

const dom = new JSDOM(`<!doctype html><html><head></head><body><div id="app"></div></body></html>`, {
	url: `${BASE}/design/${INV}`,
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
globalThis.fetch = mockFetch;

const errors = [];
window.addEventListener('error', (e) => errors.push(String(e.message ?? e.error)));

await import('file://' + bundlePath);

// ---- Pembantu interaksi ----
const doc = window.document;
const results = [];
function probe(name, ok) {
	results.push([name, !!ok]);
	console.log(`${ok ? 'OK  ' : 'GAGAL'} ${name}`);
}
function findButton(root, text) {
	return [...root.querySelectorAll('button')].find((b) => b.textContent.trim() === text) ?? null;
}
function sectionCard(label) {
	return (
		[...doc.querySelectorAll('details.section-item')].find((d) =>
			d.querySelector('summary')?.textContent.includes(label)
		) ?? null
	);
}
function setInput(el, value) {
	el.value = value;
	el.dispatchEvent(new window.Event('input', { bubbles: true }));
}
function setSelect(el, value) {
	el.value = value;
	el.dispatchEvent(new window.Event('change', { bubbles: true }));
}

// ---- Jalankan skenario ----
const tabSection = await until(() =>
	[...doc.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Section')
);
if (!tabSection) {
	probe('editor termuat (tab Section ditemukan)', false);
} else {
	tabSection.click();
	const card = await until(() => sectionCard('Mempelai'));
	probe('editor termuat & section Mempelai tampil', !!card);

	if (card) {
		// 1. Grup Atur Tampilan + field-fieldnya
		const group = card.querySelector('details.display-group');
		probe('grup "Atur Tampilan" tampil di section Mempelai', !!group && group.textContent.includes('Atur Tampilan'));
		const alignSel = group?.querySelector('select[id$="-align"]');
		const headingInput = group?.querySelector('input[id$="-heading"]');
		const eyebrowInput = group?.querySelector('input[id$="-eyebrow"]');
		probe('select perataan (align) ada', !!alignSel);
		probe('isian judul section ada, maxlength 80', !!headingInput && headingInput.getAttribute('maxlength') === '80');
		probe('isian eyebrow ada, maxlength 40', !!eyebrowInput && eyebrowInput.getAttribute('maxlength') === '40');

		// 2. Chip aksen: hanya swatch yang didefinisikan tema (sogan)
		const chips = [...(group?.querySelectorAll('.accent-row .chip-btn') ?? [])].map((b) =>
			b.textContent.trim()
		);
		probe('chip aksen "Sogan" (swatch tema) ditawarkan', chips.some((t) => t.includes('Sogan')));
		probe('chip aksen "Warna tema" ditawarkan', chips.some((t) => t.includes('Warna tema')));
		probe('chip "Aksen"/"Redup" TIDAK ditawarkan (tidak didefinisikan tema)',
			!chips.some((t) => t === 'Aksen' || t === 'Redup'));

		// 3. Ubah tampilan -> simpan -> payload benar.
		// Jeda antar-interaksi WAJIB: Svelte menyegarkan props anak antar-task;
		// menembakkan semua event sinkron dalam satu task membuat handler
		// membaca props basi (pengguna nyata tidak pernah secepat itu).
		const jeda = () => sleep(150);
		setSelect(alignSel, 'kiri');
		await jeda();
		const soganChip = [...group.querySelectorAll('.accent-row .chip-btn')].find((b) =>
			b.textContent.includes('Sogan')
		);
		soganChip.click();
		await jeda();
		setInput(headingInput, 'Dua Hati Satu Tujuan Baru');
		await jeda();
		setInput(eyebrowInput, 'Keluarga Besar');
		await jeda();
		const saveBtn = await until(() => {
			const b = findButton(doc, 'Simpan section (draf)');
			return b && !b.disabled ? b : null;
		});
		probe('tombol Simpan section aktif sesudah perubahan', !!saveBtn);
		saveBtn.click();
		const put1 = await until(() => (putPayloads.length >= 1 ? putPayloads[0] : null));
		probe('PUT /sections terkirim', !!put1);
		const couple1 = put1?.sections.find((s) => s.type === 'couple');
		probe('payload: display.align = "kiri"', couple1?.config?.display?.align === 'kiri');
		probe('payload: display.accent = "sogan"', couple1?.config?.display?.accent === 'sogan');
		probe('payload: heading tertimpa', couple1?.config?.heading === 'Dua Hati Satu Tujuan Baru');
		probe('payload: eyebrow tertimpa', couple1?.config?.eyebrow === 'Keluarga Besar');

		// 4. Atur ulang tampilan -> simpan -> bersih.
		// Sesudah simpan pertama, id section diganti server (s1 -> srv-1)
		// sehingga instance form dibuat ulang: tunggu instance BARU terpasang
		// (id input berawalan disp-srv-) sebelum mengklik, agar klik tidak
		// mengenai node lama yang sudah lepas dari DOM.
		const card2 = await until(() => {
			const c = sectionCard('Mempelai');
			return c?.querySelector('input[id^="disp-srv-"][id$="-heading"]') ? c : null;
		});
		const resetBtn = [...card2.querySelectorAll('button')].find((b) =>
			b.textContent.trim().startsWith('Atur ulang tampilan')
		);
		probe('tombol "Atur ulang tampilan" ada & aktif (ada timpaan)', !!resetBtn && !resetBtn.disabled);
		resetBtn.click();
		await sleep(200);
		const saveBtn2 = await until(() => {
			const b = findButton(doc, 'Simpan section (draf)');
			return b && !b.disabled ? b : null;
		}, 5000);
		if (!saveBtn2) {
			console.log('DIAGNOSTIK: sesudah atur-ulang, tombol simpan tidak aktif.');
			console.log('teks sekitar:', (doc.body.textContent ?? '').replace(/\s+/g, ' ').slice(0, 600));
			console.log('error sejauh ini:', errors.join(' | ') || '(tidak ada)');
		}
		probe('tombol simpan aktif sesudah atur ulang', !!saveBtn2);
		saveBtn2?.click();
		const put2 = await until(() => (putPayloads.length >= 2 ? putPayloads[1] : null));
		const couple2 = put2?.sections.find((s) => s.type === 'couple');
		probe(
			'sesudah atur ulang: display/eyebrow/heading hilang dari payload',
			!!couple2 && !('display' in couple2.config) && !('eyebrow' in couple2.config) && !('heading' in couple2.config)
		);

		// 5. Duplikat + urungkan (tunggu render pasca-simpan kedua menetap)
		await sleep(400);
		const card3 = sectionCard('Mempelai');
		const dupBtn = [...card3.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Duplikat');
		dupBtn.click();
		await sleep(300);
		console.log(
			'ringkasan section sesudah duplikat:',
			[...doc.querySelectorAll('details.section-item summary')].map((s) => s.textContent.trim()).join(' | ')
		);
		const countAfterDup = [...doc.querySelectorAll('details.section-item')].filter((d) =>
			d.querySelector('summary')?.textContent.includes('Mempelai')
		).length;
		probe('duplikat menambah section Mempelai (jadi 2)', countAfterDup === 2);
		const undoBtn = findButton(doc, '↩ Urungkan');
		probe('tombol Urungkan aktif sesudah duplikat', !!undoBtn && !undoBtn.disabled);
		undoBtn.click();
		await sleep(150);
		const countAfterUndo = [...doc.querySelectorAll('details.section-item')].filter((d) =>
			d.querySelector('summary')?.textContent.includes('Mempelai')
		).length;
		probe('urungkan mengembalikan jumlah Mempelai ke 1', countAfterUndo === 1);
	}
}

console.log('===== ERROR JS =====');
console.log(errors.length ? errors.join('\n') : '(tidak ada)');
const fail = results.some(([, ok]) => !ok) || errors.length > 0;
console.log(fail ? 'SMOKE DISPLAY: GAGAL' : 'SMOKE DISPLAY: LULUS');
if (fail) process.exitCode = 2;
