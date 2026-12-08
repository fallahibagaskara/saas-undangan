// Smoke test jsdom untuk kontrol editor enum per-tipe §3.3 gelombang 2
// Fase A (QA-G2-01) — TANPA API hidup: fetch di-mock penuh, payload
// PUT /sections ditangkap. Pola harness sama dengan smoke-display.mjs.
//
// Yang dibuktikan:
//  1. Kontrol §3.3 tampil di form section terkait dengan opsi enum yang
//     persis skema: cover.charSize/valign, couple.layout (+berdampingan)
//     & couple.order, gallery.columns/ratio, events.style,
//     story.linePosition.
//  2. Keadaan bawaan: kunci §3.3 absen dari config (select menunjukkan
//     "— pilih —"), couple.layout tetap bawaan fixture ("potret").
//  3. Memilih nilai lalu Simpan mengirim payload §3.3 yang dipilih —
//     gallery.columns terkirim sebagai ANGKA 3 (skema integer), bukan
//     string "3".
//  4. Kontrol yang tidak disentuh (story.linePosition di putaran 1)
//     TIDAK menulis kunci di payload.
//  5. Mengembalikan select ke "— pilih —" (putaran 2, cover.valign)
//     menghapus kunci dari payload; nilai lain yang sudah dipilih tetap.
//
// Prasyarat: `npm run build` sudah jalan. Jalankan: node scripts/smoke-g2-fields.mjs
import pkg from 'jsdom';
import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __dirname = dirname(fileURLToPath(import.meta.url));
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';
const INV = 'inv-g2-uji';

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

// ---- Data uji + mock API (pola smoke-display.mjs) ----
const THEME_TOKENS = {
	colors: { bg: '#FAF6EF', surface: '#FFFFFF', text: '#26221C', accent: '#C6A15B', accentText: '#7A5A1E' },
	swatches: { sogan: '#7A4A2B' }
};
let serverSections = [
	{ id: 's0', type: 'cover', variant: 'default', position: 0, enabled: true, config: { latar: 'ornamen', showCountdown: true } },
	{ id: 's1', type: 'couple', variant: 'default', position: 1, enabled: true, config: { layout: 'potret', showParents: true } },
	{ id: 's2', type: 'events', variant: 'default', position: 2, enabled: true, config: { showMaps: true, showCalendar: true } },
	{ id: 's3', type: 'gallery', variant: 'default', position: 3, enabled: true, config: { layout: 'grid', assetIds: [] } },
	{ id: 's4', type: 'story', variant: 'default', position: 4, enabled: true, config: { entries: [] } }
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
		return json({ id: 'u1', display_name: 'QA G2', email: 'qa@contoh.id', role: 'customer' });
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
		return json({ id: INV, title: 'Uji G2', slug: 'uji-g2', status: 'draft', current_version: 0, published_at: null });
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
function sel(id) {
	return doc.querySelector(`#${id}`);
}
function optionValues(el) {
	return el ? [...el.options].map((o) => o.value) : [];
}
function setSelect(el, value) {
	el.value = value;
	el.dispatchEvent(new window.Event('change', { bubbles: true }));
}
async function clickSave(expectedPuts) {
	const btn = await until(() => {
		const b = findButton(doc, 'Simpan section (draf)');
		return b && !b.disabled ? b : null;
	});
	if (!btn) return null;
	btn.click();
	return until(() => (putPayloads.length >= expectedPuts ? putPayloads[expectedPuts - 1] : null));
}

// ---- Jalankan skenario ----
const tabSection = await until(() =>
	[...doc.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Section')
);
if (!tabSection) {
	probe('editor termuat (tab Section ditemukan)', false);
} else {
	tabSection.click();
	const firstSel = await until(() => sel('f-cover-charSize'));
	probe('editor termuat & form section tampil', !!firstSel);

	// 1. Kontrol + opsi enum persis skema
	const charSize = sel('f-cover-charSize');
	const valign = sel('f-cover-valign');
	const cLayout = sel('f-couple-layout');
	const cOrder = sel('f-couple-order');
	const gColumns = sel('f-gallery-columns');
	const gRatio = sel('f-gallery-ratio');
	const eStyle = sel('f-events-style');
	const sLine = sel('f-story-linePosition');
	probe('cover: select Ukuran karakter (charSize) tampil', !!charSize);
	probe('cover: opsi charSize = kecil/sedang/besar',
		JSON.stringify(optionValues(charSize)) === JSON.stringify(['', 'kecil', 'sedang', 'besar']));
	probe('cover: opsi valign = atas/tengah/bawah',
		JSON.stringify(optionValues(valign)) === JSON.stringify(['', 'atas', 'tengah', 'bawah']));
	probe('couple: opsi layout memuat "berdampingan"',
		optionValues(cLayout).includes('berdampingan'));
	probe('couple: opsi order = wanita-dulu/pria-dulu',
		JSON.stringify(optionValues(cOrder)) === JSON.stringify(['', 'wanita-dulu', 'pria-dulu']));
	probe('gallery: opsi columns = 2/3',
		JSON.stringify(optionValues(gColumns)) === JSON.stringify(['', '2', '3']));
	probe('gallery: opsi ratio = potret/landscape/kotak',
		JSON.stringify(optionValues(gRatio)) === JSON.stringify(['', 'potret', 'landscape', 'kotak']));
	probe('events: opsi style = kartu/garis',
		JSON.stringify(optionValues(eStyle)) === JSON.stringify(['', 'kartu', 'garis']));
	probe('story: opsi linePosition = kiri/tengah',
		JSON.stringify(optionValues(sLine)) === JSON.stringify(['', 'kiri', 'tengah']));

	// 2. Keadaan bawaan: select §3.3 kosong; layout couple tetap fixture.
	probe('bawaan: charSize/valign/order/columns/ratio/style/linePosition semua kosong',
		[charSize, valign, cOrder, gColumns, gRatio, eStyle, sLine].every((el) => el && el.value === ''));
	probe('bawaan: layout couple = "potret" (dari config fixture)', cLayout?.value === 'potret');

	// 3. Pilih nilai (linePosition SENGAJA ditunda ke putaran 2).
	// Jeda antar-interaksi wajib — pola smoke-display: handler membaca
	// props segar antar-task.
	const jeda = () => sleep(150);
	setSelect(charSize, 'besar'); await jeda();
	setSelect(valign, 'atas'); await jeda();
	setSelect(cLayout, 'berdampingan'); await jeda();
	setSelect(cOrder, 'pria-dulu'); await jeda();
	setSelect(gColumns, '3'); await jeda();
	setSelect(gRatio, 'kotak'); await jeda();
	setSelect(eStyle, 'garis'); await jeda();

	const put1 = await clickSave(1);
	probe('PUT /sections putaran 1 terkirim', !!put1);
	const byType1 = Object.fromEntries((put1?.sections ?? []).map((s) => [s.type, s.config]));
	probe('payload: cover.charSize = "besar"', byType1.cover?.charSize === 'besar');
	probe('payload: cover.valign = "atas"', byType1.cover?.valign === 'atas');
	probe('payload: couple.layout = "berdampingan"', byType1.couple?.layout === 'berdampingan');
	probe('payload: couple.order = "pria-dulu"', byType1.couple?.order === 'pria-dulu');
	probe('payload: gallery.columns = 3 sebagai ANGKA', byType1.gallery?.columns === 3 && typeof byType1.gallery?.columns === 'number');
	probe('payload: gallery.ratio = "kotak"', byType1.gallery?.ratio === 'kotak');
	probe('payload: events.style = "garis"', byType1.events?.style === 'garis');
	probe('payload: story.linePosition TIDAK tertulis (belum disentuh)',
		!!byType1.story && !('linePosition' in byType1.story));

	// 4. Putaran 2: tunggu instance form BARU (id server srv-*) menetap.
	// Tanda andal BUKAN nilai charSize (instance lama juga terbaca "besar"
	// dari interaksi putaran 1) melainkan id DisplayForm berawalan
	// "disp-srv-" yang hanya ada di instance baru — plus jeda menetap,
	// agar interaksi tidak mengenai state yang akan ditimpa respons PUT.
	const charSize2 = await until(() => {
		const el = sel('f-cover-charSize');
		const dispBaru = doc.querySelector('[id^="disp-srv-"]');
		return el && el.value === 'besar' && dispBaru ? el : null;
	});
	await sleep(300);
	probe('form pasca-simpan memuat kembali nilai tersimpan', !!charSize2);
	if (charSize2) {
		setSelect(sel('f-story-linePosition'), 'tengah'); await jeda();
		setSelect(sel('f-cover-valign'), ''); await jeda();
		const put2 = await clickSave(2);
		probe('PUT /sections putaran 2 terkirim', !!put2);
		const byType2 = Object.fromEntries((put2?.sections ?? []).map((s) => [s.type, s.config]));
		probe('payload 2: story.linePosition = "tengah"', byType2.story?.linePosition === 'tengah');
		probe('payload 2: cover.valign TERHAPUS (kembali ke bawaan)',
			!!byType2.cover && !('valign' in byType2.cover));
		probe('payload 2: cover.charSize tetap "besar"', byType2.cover?.charSize === 'besar');
		probe('payload 2: gallery.columns tetap angka 3', byType2.gallery?.columns === 3);
	}
}

console.log('===== ERROR JS =====');
console.log(errors.length ? errors.join('\n') : '(tidak ada)');
const fail = results.some(([, ok]) => !ok) || errors.length > 0;
console.log(fail ? 'SMOKE G2 FIELDS: GAGAL' : 'SMOKE G2 FIELDS: LULUS');
if (fail) process.exitCode = 2;
