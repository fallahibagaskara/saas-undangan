// Smoke test jsdom untuk Fase B evolusi editor
// (design/editor-evolution.md §4): FreeBandEditor (bidang bebas) +
// entri "Mulai dari Kosong". TANPA API hidup: fetch di-mock penuh dan
// payload ditangkap untuk dibuktikan isinya (pola smoke-display.mjs).
//
// Skenario "editor" membuktikan:
//  1. Section bebas membuka FreeBandEditor (bukan form biasa).
//  2. Tambah elemen tiap kind (teks/stiker/tombol/pemisah langsung;
//     gambar lewat MediaPicker dari pustaka perangkat) mengubah payload
//     PUT /sections dengan bentuk sesuai kontrak server.
//  3. Stepper Lebar & Posisi X mengubah w/x elemen terpilih di payload.
//  4. Seret (simulasi pointer: down pada elemen, move/up di window,
//     rect bidang di-stub) mengubah x/y sebagai persen di payload.
//     BATAS JUJUR: jsdom tidak punya layout/PointerEvent asli — yang
//     dibuktikan adalah rantai handler pointer → persen → payload;
//     rasa seret di browser asli tetap wilayah QA visual Nadia.
//  5. Batas 12 elemen ditegakkan UI: tombol tambah nonaktif + pesan.
//
// Skenario "kosong" membuktikan halaman Design mengirim mode yang benar:
// "Buat dari template" -> POST /v1/invitations TANPA mode;
// "Mulai dari kosong"  -> POST dengan {"mode": "kosong"}.
//
// Jalankan: node scripts/smoke-bebas.mjs   (menjalankan kedua skenario)
// Prasyarat: `npm run build` sudah jalan.
import pkg from 'jsdom';
import { readdirSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const { JSDOM } = pkg;
const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);
const DASH = join(__dirname, '..');
const BASE = 'http://127.0.0.1:4173';

const scenario = process.argv[2];
if (!scenario) {
	let fail = false;
	for (const s of ['editor', 'kosong']) {
		console.log(`\n########## SKENARIO: ${s} ##########`);
		const r = spawnSync(process.execPath, [__filename, s], { stdio: 'inherit' });
		if (r.status !== 0) fail = true;
	}
	console.log(fail ? 'SMOKE BEBAS: GAGAL' : 'SMOKE BEBAS: LULUS');
	process.exit(fail ? 2 : 0);
}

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

function json(body, status = 200) {
	return new Response(JSON.stringify(body), {
		status,
		headers: { 'Content-Type': 'application/json' }
	});
}

const results = [];
function probe(name, ok) {
	results.push([name, !!ok]);
	console.log(`${ok ? 'OK  ' : 'GAGAL'} ${name}`);
}

async function boot(url, mockFetch, seed) {
	const assets = readdirSync(join(DASH, 'dist', 'assets')).filter((f) => /^index-.*\.js$/.test(f));
	if (assets.length !== 1) throw new Error(`bundle tidak unik: ${assets.join(', ')}`);
	const dom = new JSDOM(
		`<!doctype html><html><head></head><body><div id="app"></div></body></html>`,
		{ url, pretendToBeVisual: true }
	);
	const { window } = dom;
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
			/* abaikan */
		}
	}
	globalThis.window = window;
	globalThis.fetch = mockFetch;
	const errors = [];
	window.addEventListener('error', (e) => errors.push(String(e.message ?? e.error)));
	if (seed) seed(window);
	await import('file://' + join(DASH, 'dist', 'assets', assets[0]));
	return { window, doc: window.document, errors };
}

function findButton(root, text) {
	return (
		[...root.querySelectorAll('button')].find((b) => b.textContent.trim() === text) ?? null
	);
}
const jeda = () => sleep(150);

// ============================ SKENARIO EDITOR ============================
if (scenario === 'editor') {
	const INV = 'inv-bebas-uji';
	const ASSET_ID = '123e4567-e89b-42d3-a456-426614174000';
	let serverSections = [
		{ id: 's0', type: 'cover', variant: 'default', position: 0, enabled: true, config: { latar: 'ornamen', showCountdown: true } },
		{ id: 's1', type: 'bebas', variant: 'default', position: 1, enabled: true, config: { ratio: 'potret', surface: 'dasar', elements: [] } }
	];
	const putPayloads = [];

	async function mockFetch(input, init = {}) {
		const url = new URL(typeof input === 'string' ? input : input.url, BASE);
		const path = url.pathname;
		const method = (init.method ?? 'GET').toUpperCase();
		if (path === '/v1/me') return json({ id: 'u1', display_name: 'QA Bebas', email: 'qa@contoh.id', role: 'customer' });
		if (path === '/v1/themes') return json({ items: [] });
		if (path === '/v1/orders') return json({ orders: [], total: 0 });
		if (path === `/v1/invitations/${INV}`) {
			return json({ id: INV, title: 'Uji Bebas', slug: 'uji-bebas', status: 'draft', current_version: 0, published_at: null });
		}
		if (path === `/v1/invitations/${INV}/data`) return json({ themeSlug: 'arunika' });
		if (path === `/v1/invitations/${INV}/sections` && method === 'GET') return json({ items: serverSections });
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

	const { window, doc, errors } = await boot(`${BASE}/design/${INV}`, mockFetch, (win) => {
		win.localStorage.setItem(
			`su-media-${INV}`,
			JSON.stringify([
				{
					asset_id: ASSET_ID,
					storage_key: `media/${ASSET_ID}.png`,
					content_type: 'image/png',
					size_bytes: 2048,
					kind: 'image',
					created_at: new Date().toISOString()
				}
			])
		);
	});

	function bebasCard() {
		return (
			[...doc.querySelectorAll('details.section-item')].find((d) =>
				d.querySelector('summary')?.textContent.includes('Block Bebas')
			) ?? null
		);
	}
	async function saveAndGetPut(idx) {
		const btn = await until(() => {
			const b = findButton(doc, 'Simpan section (draf)');
			return b && !b.disabled ? b : null;
		});
		if (!btn) return null;
		btn.click();
		return until(() => (putPayloads.length > idx ? putPayloads[idx] : null));
	}
	const bebasOf = (put) => put?.sections.find((s) => s.type === 'bebas');

	const tabSection = await until(() =>
		[...doc.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Section')
	);
	probe('editor termuat (tab Section ditemukan)', !!tabSection);
	tabSection?.click();

	const card = await until(() => {
		const c = bebasCard();
		return c?.querySelector('.free-band') ? c : null;
	});
	probe('section Block Bebas membuka FreeBandEditor', !!card);

	if (card) {
		// 2. Tambah elemen tiap kind.
		findButton(card, '+ Teks')?.click();
		await jeda();
		findButton(card, '+ Stiker')?.click();
		await jeda();
		findButton(card, '+ Tombol')?.click();
		await jeda();
		findButton(card, '+ Pemisah')?.click();
		await jeda();
		findButton(card, '+ Gambar')?.click();
		const picker = await until(() => doc.querySelector('.picker'));
		probe('pemilih media terbuka untuk elemen gambar', !!picker);
		const cell = await until(() => doc.querySelector('.picker .asset-cell'));
		cell?.click();
		await jeda();
		const pakai = [...doc.querySelectorAll('.picker button')].find((b) =>
			b.textContent.trim().startsWith('Pakai')
		);
		pakai?.click();
		await jeda();
		const elCount = card.querySelectorAll('.band-el').length;
		probe('5 elemen tampil di bidang pratinjau', elCount === 5);

		const put1 = await saveAndGetPut(0);
		probe('PUT /sections #1 terkirim', !!put1);
		const els1 = bebasOf(put1)?.config?.elements ?? [];
		probe(
			'payload: urutan kind [teks, stiker, tombol, pemisah, gambar]',
			JSON.stringify(els1.map((e) => e.kind)) ===
				JSON.stringify(['teks', 'stiker', 'tombol', 'pemisah', 'gambar'])
		);
		probe(
			'payload: teks bawaan benar (text/w/x)',
			els1[0]?.text === 'Teks baru' && els1[0]?.w === 80 && els1[0]?.x === 10
		);
		probe(
			'payload: stiker bawa set tanpa pose & tanpa w',
			els1[1]?.set === 'floral' && !('pose' in els1[1]) && !('w' in els1[1])
		);
		probe(
			'payload: tombol bawaan benar (label/url https/w>=30)',
			els1[2]?.label === 'Kunjungi' && els1[2]?.url === 'https://' && els1[2]?.w >= 30
		);
		probe('payload: gambar memakai assetId dari pemilih', els1[4]?.assetId === ASSET_ID);
		probe(
			'payload: ratio & surface bidang ikut terkirim',
			bebasOf(put1)?.config?.ratio === 'potret' && bebasOf(put1)?.config?.surface === 'dasar'
		);

		// 3. Stepper pada instance BARU pasca-simpan (elemen terpilih = teks).
		// Wajib menunggu instance baru: penanda id DisplayForm berubah ke
		// disp-srv-* sesudah server mengganti id section (pelajaran
		// smoke-display) — mengklik instance lama yang akan dibuang membuat
		// perubahan hilang/tersasar ke elemen terpilih lama.
		const card2 = await until(() => {
			const c = bebasCard();
			return c?.querySelector('[id^="disp-srv-"]') && c?.querySelector('.fb-props') ? c : null;
		});
		probe('panel properti elemen tampil pada instance baru', !!card2);
		const tambahLebar = card2?.querySelector('button[aria-label="Tambah Lebar"]');
		const tambahX = card2?.querySelector('button[aria-label="Tambah Posisi X"]');
		probe('stepper Lebar & Posisi X ada', !!tambahLebar && !!tambahX);
		tambahLebar?.click();
		await jeda();
		tambahX?.click();
		await jeda();
		const put2 = await saveAndGetPut(1);
		const teks2 = bebasOf(put2)?.config?.elements?.[0];
		probe('payload: stepper Lebar +5 (w 80 -> 85)', teks2?.w === 85);
		probe('payload: stepper Posisi X +5 (x 10 -> 15)', teks2?.x === 15);

		// 4. Seret: rect bidang di-stub 400x520; geser (-40px, +104px) =
		// (-10%, +20%) -> x 15->5, y 10->30 (snap 5%). Arah X sengaja ke
		// KIRI: sesudah stepper, teks w=85 & x=15 (x+w=100 persis) —
		// geser kanan memang harus ditahan clamp geometri.
		const card3 = await until(() => {
			const c = bebasCard();
			const lebar = c?.querySelector('.fb-props input[aria-label="Lebar"]');
			// Instance hidup pasca-simpan #2 membawa keadaan stepper (w=85).
			return c?.querySelector('.band-field .band-el') && lebar?.value === '85' ? c : null;
		});
		const field = card3?.querySelector('.band-field');
		field.getBoundingClientRect = () => ({
			left: 0, top: 0, width: 400, height: 520, right: 400, bottom: 520, x: 0, y: 0,
			toJSON: () => ({})
		});
		const elDiv = field.querySelector('.band-el');
		const pev = (type, x, y) => {
			const e = new window.Event(type, { bubbles: true, cancelable: true });
			Object.defineProperty(e, 'clientX', { value: x });
			Object.defineProperty(e, 'clientY', { value: y });
			return e;
		};
		elDiv.dispatchEvent(pev('pointerdown', 50, 60));
		await jeda();
		window.dispatchEvent(pev('pointermove', 10, 164));
		await jeda();
		window.dispatchEvent(pev('pointerup', 10, 164));
		await jeda();
		const put3 = await saveAndGetPut(2);
		const teks3 = bebasOf(put3)?.config?.elements?.[0];
		probe('payload: seret mengubah x sebagai persen (15 -> 5)', teks3?.x === 5);
		probe('payload: seret mengubah y sebagai persen (10 -> 30)', teks3?.y === 30);

		// 5. Batas 12 elemen di UI.
		const card4 = await until(() => {
			const c = bebasCard();
			return c?.querySelector('.free-band') ? c : null;
		});
		// Tunggu keadaan pasca-simpan #3 menetap (label hitungan "(5 / 12)")
		// sebelum mengklik — klik pada instance yang sedang diganti bisa
		// hilang. Lalu klik sampai penuh, seperti pengguna nyata.
		await until(() => (card4.textContent ?? '').includes('Tambah elemen (5 / 12)'));
		for (let k = 0; k < 10; k++) {
			if ((card4.textContent ?? '').includes('Tambah elemen (12 / 12)')) break;
			findButton(card4, '+ Teks')?.click();
			await sleep(200);
		}
		const addTeksBtn = findButton(card4, '+ Teks');
		probe(
			'tombol tambah nonaktif pada 12 elemen',
			!!addTeksBtn && addTeksBtn.disabled
		);
		probe(
			'pesan bidang penuh tampil',
			(card4.textContent ?? '').includes('Bidang penuh') &&
				(card4.textContent ?? '').includes('maksimal 12 elemen')
		);
	}

	console.log('===== ERROR JS =====');
	console.log(errors.length ? errors.join('\n') : '(tidak ada)');
	const fail = results.some(([, ok]) => !ok) || errors.length > 0;
	console.log(fail ? 'SKENARIO EDITOR: GAGAL' : 'SKENARIO EDITOR: LULUS');
	process.exit(fail ? 2 : 0);
}

// ============================ SKENARIO KOSONG ============================
if (scenario === 'kosong') {
	const posts = [];
	async function mockFetch(input, init = {}) {
		const url = new URL(typeof input === 'string' ? input : input.url, BASE);
		const path = url.pathname;
		const method = (init.method ?? 'GET').toUpperCase();
		if (path === '/v1/me') return json({ id: 'u1', display_name: 'QA Kosong', email: 'qa@contoh.id', role: 'customer' });
		if (path === '/v1/invitations' && method === 'GET') return json({ items: [], total: 0 });
		if (path === '/v1/invitations' && method === 'POST') {
			const body = JSON.parse(init.body);
			posts.push(body);
			return json({
				id: 'inv-baru', owner_id: 'u1', slug: 'und-baru', title: '', status: 'draft',
				current_version: 0, created_at: new Date().toISOString(), updated_at: new Date().toISOString()
			});
		}
		if (path === '/v1/orders') {
			return json({
				orders: [
					{ id: 'ord-uji-1', public_code: 'ORD-UJI-1', package_code: 'intimate', status: 'fulfilled' }
				],
				total: 1
			});
		}
		return json({ detail: `mock: tidak dikenal ${method} ${path}` }, 404);
	}

	const { doc, errors } = await boot(`${BASE}/design`, mockFetch, null);

	const templateBtn = await until(() => findButton(doc, 'Buat dari template'));
	const kosongBtn = await until(() => findButton(doc, 'Mulai dari kosong'));
	probe('dua pilihan mode tampil di halaman Design', !!templateBtn && !!kosongBtn);

	templateBtn?.click();
	const post1 = await until(() => (posts.length >= 1 ? posts[0] : null));
	probe('POST template terkirim', !!post1);
	probe(
		'POST template: order_id benar & TANPA mode',
		post1?.order_id === 'ord-uji-1' && !('mode' in (post1 ?? {}))
	);

	await sleep(300);
	const kosongBtn2 = await until(() => {
		const b = findButton(doc, 'Mulai dari kosong');
		return b && !b.disabled ? b : null;
	});
	kosongBtn2?.click();
	const post2 = await until(() => (posts.length >= 2 ? posts[1] : null));
	probe('POST kosong terkirim', !!post2);
	probe(
		'POST kosong: {"order_id", "mode": "kosong"}',
		post2?.order_id === 'ord-uji-1' && post2?.mode === 'kosong'
	);

	console.log('===== ERROR JS =====');
	console.log(errors.length ? errors.join('\n') : '(tidak ada)');
	const fail = results.some(([, ok]) => !ok) || errors.length > 0;
	console.log(fail ? 'SKENARIO KOSONG: GAGAL' : 'SKENARIO KOSONG: LULUS');
	process.exit(fail ? 2 : 0);
}
