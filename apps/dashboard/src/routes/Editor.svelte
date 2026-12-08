<!-- Editor undangan — halaman Design per undangan.
     Tab: Data (isi undangan) | Section (block) | Tamu | Media | Terbitkan.
     Pratinjau = render sungguhan renderer Go (POST /v1/invitations/{id}/preview)
     di dalam iframe srcdoc — BUKAN renderer kedua di Svelte. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from '../lib/router';
	import { api, ApiError } from '../lib/api';
	import { ACCENT_LABELS, ACCENT_SWATCH_KEYS, MOTION_PRESETS, SECTION_TYPES, SECTION_TYPE_MAP, THEMES, TITLED_SECTION_TYPES, eventKindLabel, parseThemeTokens, sectionLabel, type AccentChoice, type ThemeDef } from '../lib/sections';
	import { formatDateTime } from '../lib/format';
	import SectionForm from '../lib/components/SectionForm.svelte';
	import DisplayForm from '../lib/components/DisplayForm.svelte';
	import FreeBandEditor from '../lib/components/FreeBandEditor.svelte';
	import { MAX_BANDS_PER_INVITATION } from '../lib/bebas';
	import GuestManager from '../lib/components/GuestManager.svelte';
	import AssetThumb from '../lib/components/AssetThumb.svelte';
	import {
		ACCEPT_ATTR,
		collectSectionAssetIds,
		countQuotaUsage,
		formatBytes,
		loadLibrary,
		saveLibrary,
		uploadMedia,
		validateFile,
		type LibraryAsset
	} from '../lib/media';
	import type {
		InvitationData,
		InvitationDTO,
		InvitationEvent,
		InvitationAccount,
		InvitationVariantDTO,
		InvitationVersion,
		PackageDTO,
		SectionDTO,
		ThemeDTO,
		VariantDataOverride
	} from '../lib/types';

	interface Props {
		id: string;
	}
	let { id }: Props = $props();

	type Tab = 'data' | 'sections' | 'guests' | 'media' | 'publish';
	let tab = $state<Tab>('data');

	let loading = $state(true);
	let error = $state('');
	let invitation = $state<InvitationDTO | null>(null);
	let data = $state<InvitationData>({});
	let sections = $state<SectionDTO[]>([]);
	let packages = $state<PackageDTO[]>([]);
	let versions = $state<InvitationVersion[]>([]);
	let library = $state<LibraryAsset[]>([]);
	let libLoaded = $state(false);
	$effect.pre(() => {
		if (!libLoaded) {
			library = loadLibrary(id);
			libLoaded = true;
		}
	});

	// Pemilih tema: daftar hidup dari katalog server (GET /v1/themes);
	// THEMES statis hanya fallback bila fetch gagal.
	let themeOptions = $state<ThemeDef[]>(THEMES);

	let dataDirty = $state(false);
	let sectionsDirty = $state(false);
	let saving = $state(false);
	let saveMsg = $state('');
	let saveErr = $state('');

	// Pratinjau
	let previewHtml = $state('');
	let previewSize = $state(0);
	let previewLoading = $state(false);
	let previewErr = $state('');
	let device = $state<'phone' | 'desktop'>('phone');

	// Terbitkan / slug
	let metaTitle = $state('');
	let metaSlug = $state('');
	let publishBusy = $state(false);
	let publishMsg = $state('');

	// Media tab
	let uploadErr = $state('');
	let uploadProgress = $state('');
	let uploading = $state(false);

	// Kuota paket diambil dari order lunas user (PackageDTO tidak membawa id,
	// jadi pencocokan lewat package_code order) — lihat loadQuota.
	let quotaPkg = $state<PackageDTO | null>(null);
	const galleryQuota = $derived(quotaPkg?.limits.gallery_assets ?? null);
	const videoQuota = $derived(
		quotaPkg?.limits.video_assets ?? quotaPkg?.limits.gallery_videos ?? 0
	);
	const dualLanguage = $derived(quotaPkg?.limits.dual_language === true);
	const sectionAssetIds = $derived(collectSectionAssetIds(sections));
	const usage = $derived(countQuotaUsage(library, sectionAssetIds));

	// Pilihan warna aksen untuk grup Atur Tampilan, dari tema undangan ini:
	// "tema" selalu ada; kunci swatch lain hanya bila tema mendefinisikannya.
	const accentChoices = $derived.by((): AccentChoice[] => {
		const theme =
			themeOptions.find((t) => t.slug === (data.themeSlug ?? 'arunika')) ?? null;
		const out: AccentChoice[] = [
			{ key: 'tema', label: ACCENT_LABELS.tema, hex: theme?.accentHex }
		];
		for (const k of ACCENT_SWATCH_KEYS) {
			const hex = theme?.swatches?.[k];
			if (hex) out.push({ key: k, label: ACCENT_LABELS[k], hex });
		}
		return out;
	});

	const THEME_CATEGORY_LABEL: Record<string, string> = {
		adat: 'Adat',
		floral: 'Floral',
		klasik: 'Klasik',
		modern: 'Modern',
		spiritual: 'Spiritual',
		retro: 'Retro',
		seasonal: 'Seasonal',
		brush: 'Brush'
	};

	async function loadThemes() {
		try {
			const res = await api.listThemes();
			const items: ThemeDTO[] = res.items ?? [];
			if (items.length > 0) {
				themeOptions = items.map((t) => {
					// Token dibawa untuk grup Atur Tampilan: pilihan warna
					// aksen section hanya boleh menawarkan swatch yang
					// benar-benar didefinisikan tema (server menolak sisanya).
					const parsed = parseThemeTokens(t.tokens);
					return {
						slug: t.slug,
						name: t.name,
						category: t.category,
						desc: `${THEME_CATEGORY_LABEL[t.category] ?? t.category} · ${t.is_premium ? 'Premium' : 'Standar'}`,
						accentHex: parsed.accentHex,
						swatches: parsed.swatches
					};
				});
			}
		} catch {
			/* fallback: daftar statis THEMES (2 tema awal) tetap tampil */
		}
	}

	async function loadQuota() {
		try {
			const ords = await api.listOrders();
			const paid = ords.orders.find((o) => o.status === 'paid' || o.status === 'fulfilled');
			if (!paid) return;
			const pkgs = await api.listPackages();
			packages = pkgs.packages ?? [];
			quotaPkg = packages.find((p) => p.code === paid.package_code) ?? null;
		} catch {
			/* kuota tetap ditampilkan sebagai tidak diketahui */
		}
	}

	async function loadAll() {
		loading = true;
		error = '';
		try {
			const [inv, d, s, v] = await Promise.all([
				api.getInvitation(id),
				api.getInvitationData(id),
				api.getSections(id),
				api.listVersions(id)
			]);
			invitation = inv;
			data = d ?? {};
			sections = (s.items ?? []).sort((a, b) => a.position - b.position);
			resetUndo();
			versions = v.items ?? [];
			await loadVariants();
			metaTitle = inv.title;
			metaSlug = inv.slug;
			await loadQuota();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat undangan.';
		} finally {
			loading = false;
		}
	}

	async function refreshPreview() {
		if (!invitation) return;
		previewLoading = true;
		previewErr = '';
		try {
			// Pratinjau mengikuti konteks yang sedang diedit: varian aktif
			// dirender dari section varian, basis dari section basis.
			const out = activeVariantId
				? await api.previewVariant(id, activeVariantId)
				: await api.previewInvitation(id);
			previewHtml = out.html;
			previewSize = out.html_size;
		} catch (err) {
			previewErr = err instanceof ApiError ? err.message : 'Pratinjau gagal dimuat.';
		} finally {
			previewLoading = false;
		}
	}

	// --- Split Invitation: varian segmen (migrasi 00017) ---
	// activeVariantId '' = section basis. Berpindah konteks memuat ulang
	// daftar section dari endpoint yang sesuai; perpindahan diblokir
	// selama ada perubahan section yang belum disimpan.
	let variants = $state<InvitationVariantDTO[]>([]);
	let activeVariantId = $state('');
	let variantBusy = $state(false);
	let variantErr = $state('');
	let newVariantKey = $state('');
	let newVariantName = $state('');
	// Timpaan data teks varian aktif (migrasi 00018). Kolom yang dikosongkan
	// = memakai data basis; formulir basis di tab Data TIDAK pernah
	// menyentuh timpaan ini, dan sebaliknya.
	let variantOverride = $state<VariantDataOverride>({});
	let overrideDirty = $state(false);
	let overrideBusy = $state(false);
	let overrideErr = $state('');

	async function loadVariantOverride(variantId: string) {
		overrideErr = '';
		if (!variantId) {
			variantOverride = {};
			overrideDirty = false;
			return;
		}
		try {
			variantOverride = (await api.getVariantData(id, variantId)) ?? {};
			overrideDirty = false;
		} catch {
			variantOverride = {};
			overrideDirty = false;
		}
	}

	function overrideSet(field: keyof VariantDataOverride, value: string) {
		variantOverride = { ...variantOverride, [field]: value };
		overrideDirty = true;
	}

	function overrideEnSet(field: 'quote' | 'closingText', value: string) {
		variantOverride = {
			...variantOverride,
			en: { ...(variantOverride.en ?? {}), [field]: value }
		};
		overrideDirty = true;
	}

	async function saveVariantOverride() {
		if (!activeVariantId) return;
		overrideBusy = true;
		overrideErr = '';
		saveMsg = '';
		try {
			// String kosong dibuang di klien (dan ditegakkan server):
			// kosong ≡ tidak menimpa, varian memakai nilai basis.
			const cleaned: VariantDataOverride = {};
			for (const k of ['brideName', 'brideFullName', 'brideParents', 'groomName', 'groomFullName', 'groomParents', 'quote', 'quoteSource', 'closingText'] as const) {
				const v = variantOverride[k];
				if (typeof v === 'string' && v.trim() !== '') cleaned[k] = v.trim();
			}
			const en: VariantDataOverride['en'] = {};
			if (variantOverride.en?.quote?.trim()) en.quote = variantOverride.en.quote.trim();
			if (variantOverride.en?.closingText?.trim()) en.closingText = variantOverride.en.closingText.trim();
			if (en.quote || en.closingText) cleaned.en = en;
			variantOverride = await api.updateVariantData(id, activeVariantId, cleaned);
			overrideDirty = false;
			saveMsg = 'Timpaan data varian tersimpan (draf). Data basis tidak berubah.';
			await refreshPreview();
		} catch (err) {
			overrideErr = err instanceof ApiError ? err.message : 'Gagal menyimpan timpaan data varian.';
		} finally {
			overrideBusy = false;
		}
	}

	async function clearVariantOverride() {
		if (!activeVariantId) return;
		if (!window.confirm('Hapus semua timpaan data varian ini? Varian akan memakai data basis sepenuhnya.')) return;
		overrideBusy = true;
		overrideErr = '';
		try {
			variantOverride = await api.updateVariantData(id, activeVariantId, {});
			overrideDirty = false;
			saveMsg = 'Timpaan data varian dihapus — varian memakai data basis.';
			await refreshPreview();
		} catch (err) {
			overrideErr = err instanceof ApiError ? err.message : 'Gagal menghapus timpaan data varian.';
		} finally {
			overrideBusy = false;
		}
	}

	async function loadVariants() {
		try {
			const out = await api.listVariants(id);
			variants = out.items ?? [];
		} catch {
			/* varian opsional — kegagalan muat tidak menghalangi editor basis */
		}
	}

	async function switchVariant(variantId: string) {
		if (variantId === activeVariantId || sectionsDirty) return;
		if (overrideDirty) {
			variantErr = 'Simpan timpaan data varian dulu (tab Data) sebelum berpindah versi.';
			return;
		}
		variantBusy = true;
		variantErr = '';
		try {
			const out = variantId
				? await api.getVariantSections(id, variantId)
				: await api.getSections(id);
			sections = (out.items ?? []).sort((a, b) => a.position - b.position);
			resetUndo();
			activeVariantId = variantId;
			await loadVariantOverride(variantId);
			await refreshPreview();
		} catch (err) {
			variantErr = err instanceof ApiError ? err.message : 'Gagal memuat section varian.';
		} finally {
			variantBusy = false;
		}
	}

	async function createVariant() {
		const key = newVariantKey.trim().toLowerCase();
		const name = newVariantName.trim();
		if (!key || !name) {
			variantErr = 'Kunci dan nama varian wajib diisi.';
			return;
		}
		variantBusy = true;
		variantErr = '';
		try {
			const v = await api.createVariant(id, key, name);
			variants = [...variants, v];
			newVariantKey = '';
			newVariantName = '';
			await switchVariant(v.id);
		} catch (err) {
			variantErr = err instanceof ApiError ? err.message : 'Gagal membuat varian.';
		} finally {
			variantBusy = false;
		}
	}

	async function deleteActiveVariant() {
		if (!activeVariantId) return;
		const v = variants.find((x) => x.id === activeVariantId);
		if (!window.confirm(`Hapus varian "${v?.name ?? ''}"? Tamu yang menetap padanya kembali ke basis.`)) return;
		variantBusy = true;
		variantErr = '';
		try {
			await api.deleteVariant(id, activeVariantId);
			variants = variants.filter((x) => x.id !== activeVariantId);
			activeVariantId = '';
			variantOverride = {};
			overrideDirty = false;
			const out = await api.getSections(id);
			sections = (out.items ?? []).sort((a, b) => a.position - b.position);
			resetUndo();
			await refreshPreview();
		} catch (err) {
			variantErr = err instanceof ApiError ? err.message : 'Gagal menghapus varian.';
		} finally {
			variantBusy = false;
		}
	}

	async function saveData() {
		saving = true;
		saveErr = '';
		saveMsg = '';
		try {
			const cleaned = cleanData(data);
			data = await api.updateInvitationData(id, cleaned);
			dataDirty = false;
			saveMsg = 'Data undangan tersimpan (draf).';
			await refreshPreview();
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Gagal menyimpan data.';
		} finally {
			saving = false;
		}
	}

	/** Buang string kosong & kunci tak dikenal agar lolos skema server. */
	function cleanData(d: InvitationData): InvitationData {
		const out: InvitationData = {};
		const str = (v: unknown): string | undefined =>
			typeof v === 'string' && v.trim() !== '' ? v.trim() : undefined;
		for (const k of ['brideName', 'brideFullName', 'brideParents', 'groomName', 'groomFullName', 'groomParents', 'quote', 'quoteSource', 'closingText', 'themeSlug', 'motionPreset', 'musicUrl'] as const) {
			const v = str(d[k]);
			if (v !== undefined) (out as Record<string, unknown>)[k] = v;
		}
		if (Array.isArray(d.events)) {
			const evs = d.events
				.filter((e) => e && typeof e.venue === 'string' && e.venue.trim() !== '')
				.map((e) => {
					const ev: InvitationEvent = { kind: e.kind, venue: e.venue.trim() };
					if (str(e.date)) ev.date = str(e.date);
					if (str(e.time)) ev.time = str(e.time);
					if (str(e.address)) ev.address = str(e.address);
					if (str(e.mapsUrl)) ev.mapsUrl = str(e.mapsUrl);
					return ev;
				});
			if (evs.length > 0) out.events = evs;
		}
		if (Array.isArray(d.accounts)) {
			const accs = d.accounts
				.filter((a) => a && a.bank?.trim() && a.holder?.trim() && a.number?.trim())
				.slice(0, 4)
				.map((a) => ({ bank: a.bank.trim(), holder: a.holder.trim(), number: a.number.trim() }));
			if (accs.length > 0) out.accounts = accs;
		}
		if (dualLanguage && d.en) {
			const en: { quote?: string; closingText?: string } = {};
			if (str(d.en.quote)) en.quote = str(d.en.quote);
			if (str(d.en.closingText)) en.closingText = str(d.en.closingText);
			if (Object.keys(en).length > 0) out.en = en;
		}
		return out;
	}

	function dataSet<K extends keyof InvitationData>(k: K, v: InvitationData[K]) {
		data = { ...data, [k]: v };
		dataDirty = true;
	}

	// --- events editor ---
	function setEvent(i: number, patch: Partial<InvitationEvent>) {
		const evs = [...(data.events ?? [])];
		evs[i] = { ...evs[i], ...patch };
		dataSet('events', evs);
	}
	function addEvent() {
		if ((data.events ?? []).length >= 8) return;
		dataSet('events', [...(data.events ?? []), { kind: 'akad', venue: '' }]);
	}
	function removeEvent(i: number) {
		dataSet(
			'events',
			(data.events ?? []).filter((_, j) => j !== i)
		);
	}

	// --- accounts editor ---
	function setAccount(i: number, patch: Partial<InvitationAccount>) {
		const accs = [...(data.accounts ?? [])];
		accs[i] = { ...accs[i], ...patch };
		dataSet('accounts', accs);
	}
	function addAccount() {
		if ((data.accounts ?? []).length >= 4) return;
		dataSet('accounts', [...(data.accounts ?? []), { bank: '', holder: '', number: '' }]);
	}
	function removeAccount(i: number) {
		dataSet(
			'accounts',
			(data.accounts ?? []).filter((_, j) => j !== i)
		);
	}

	// --- sections editor ---
	// Undo/redo SESI (rancangan Sinta §3.4.5): tumpukan potret daftar section
	// di memori klien saja — tidak menyentuh server; mekanisme permanennya
	// tetap riwayat versi terbit + rollback. Perubahan config yang mengetik
	// (tag cfg:<i>) digabung per section agar satu sesi mengetik = satu
	// langkah urungkan, bukan satu per ketukan.
	let undoStack = $state<SectionDTO[][]>([]);
	let redoStack = $state<SectionDTO[][]>([]);
	let lastEditTag = '';
	const cloneSections = (list: SectionDTO[]): SectionDTO[] =>
		JSON.parse(JSON.stringify(list)) as SectionDTO[];
	function pushUndo(tag: string) {
		if (tag === lastEditTag && tag.startsWith('cfg:')) return;
		undoStack = [...undoStack.slice(-49), cloneSections(sections)];
		redoStack = [];
		lastEditTag = tag;
	}
	function resetUndo() {
		undoStack = [];
		redoStack = [];
		lastEditTag = '';
	}
	function undoSections() {
		const prev = undoStack[undoStack.length - 1];
		if (!prev) return;
		redoStack = [...redoStack, cloneSections(sections)];
		undoStack = undoStack.slice(0, -1);
		sections = prev;
		sectionsDirty = true;
		lastEditTag = '';
	}
	function redoSections() {
		const next = redoStack[redoStack.length - 1];
		if (!next) return;
		undoStack = [...undoStack, cloneSections(sections)];
		redoStack = redoStack.slice(0, -1);
		sections = next;
		sectionsDirty = true;
		lastEditTag = '';
	}

	function updateSectionConfig(i: number, cfg: Record<string, unknown>) {
		pushUndo(`cfg:${i}`);
		sections = sections.map((s, j) => (j === i ? { ...s, config: cfg } : s));
		sectionsDirty = true;
	}
	function moveSection(i: number, dir: -1 | 1) {
		const j = i + dir;
		if (j < 0 || j >= sections.length) return;
		pushUndo('struct');
		const next = [...sections];
		[next[i], next[j]] = [next[j], next[i]];
		sections = next;
		sectionsDirty = true;
	}
	function toggleSection(i: number) {
		pushUndo('struct');
		sections = sections.map((s, j) => (j === i ? { ...s, enabled: !s.enabled } : s));
		sectionsDirty = true;
	}
	function removeSection(i: number) {
		pushUndo('struct');
		sections = sections.filter((_, j) => j !== i);
		sectionsDirty = true;
	}
	function duplicateSection(i: number) {
		pushUndo('struct');
		const src = sections[i];
		if (!src) return;
		const copy: SectionDTO = {
			...src,
			id: 'baru-' + Math.random().toString(36).slice(2, 8),
			position: i + 1,
			config: JSON.parse(JSON.stringify(src.config ?? {})) as Record<string, unknown>
		};
		sections = [...sections.slice(0, i + 1), copy, ...sections.slice(i + 1)];
		sectionsDirty = true;
	}

	// Seret-urutan (desktop): pegangan ☰ yang bisa diseret; gambar seret =
	// seluruh kartu section. Tombol ↑↓ tetap ada sebagai jalur HP/keyboard
	// (design-direction §6.2: tidak ada aksi yang hanya bisa lewat seret).
	let dragFrom = $state<number | null>(null);
	let dragOver = $state<number | null>(null);
	function onSectionDragStart(e: DragEvent, i: number) {
		dragFrom = i;
		const card = (e.currentTarget as HTMLElement).closest('.section-item');
		if (e.dataTransfer) {
			e.dataTransfer.effectAllowed = 'move';
			e.dataTransfer.setData('text/plain', String(i));
			if (card) {
				try {
					e.dataTransfer.setDragImage(card as HTMLElement, 24, 24);
				} catch {
					/* gambar seret bawaan tetap boleh */
				}
			}
		}
	}
	function onSectionDragOver(e: DragEvent, i: number) {
		if (dragFrom === null) return;
		e.preventDefault();
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
		dragOver = i;
	}
	function onSectionDrop(e: DragEvent, i: number) {
		e.preventDefault();
		const from = dragFrom;
		dragFrom = null;
		dragOver = null;
		if (from === null || from === i) return;
		pushUndo('struct');
		const next = [...sections];
		const [moved] = next.splice(from, 1);
		next.splice(i, 0, moved);
		sections = next;
		sectionsDirty = true;
	}
	function onSectionDragEnd() {
		dragFrom = null;
		dragOver = null;
	}
	let addType = $state('');
	let addErr = $state('');
	const bebasCount = $derived(sections.filter((s) => s.type === 'bebas').length);
	function addSection() {
		const def = SECTION_TYPE_MAP[addType];
		if (!def) return;
		// Kuota bidang bebas ditegakkan juga di UI (server tetap penegak
		// akhir): pesan ramah di samping pemilih, bukan penolakan simpan.
		if (def.type === 'bebas' && bebasCount >= MAX_BANDS_PER_INVITATION) {
			addErr =
				`Block Bebas maksimal ${MAX_BANDS_PER_INVITATION} per undangan — ` +
				'hapus satu bidang bebas dulu bila ingin menambah lagi.';
			return;
		}
		addErr = '';
		pushUndo('struct');
		sections = [
			...sections,
			{
				id: 'baru-' + Math.random().toString(36).slice(2, 8),
				type: def.type,
				variant: 'default',
				position: sections.length,
				enabled: true,
				config: { ...def.defaultConfig }
			}
		];
		sectionsDirty = true;
		addType = '';
	}
	/**
	 * Pesan simpan section yang bisa dipahami pengguna. Penolakan rujukan
	 * display.accent Fase A dari server berbentuk teknis ("section couple:
	 * display.accent \"sogan\" tidak didefinisikan tema …") — petakan ke
	 * arahan konkret: section mana, warna apa, dan apa yang harus dipilih.
	 * Penolakan lain tetap menampilkan pesan server apa adanya (pesan
	 * server memang sudah berbahasa Indonesia).
	 */
	function friendlySectionSaveError(err: unknown): string {
		if (!(err instanceof ApiError)) return 'Gagal menyimpan section.';
		const m = err.message.match(/section (\w+): display\.accent "(\w+)"/);
		if (m) {
			const acc = ACCENT_LABELS[m[2]] ?? m[2];
			return (
				`Section ${sectionLabel(m[1])}: warna aksen “${acc}” tidak tersedia di tema ini. ` +
				'Buka grup “Atur Tampilan” pada section itu, lalu pilih warna aksen yang tersedia untuk tema ini.'
			);
		}
		if (err.message.includes('display.accent')) {
			return (
				'Ada warna aksen section yang tidak tersedia di tema ini. Periksa grup ' +
				'“Atur Tampilan” pada tiap section, lalu pilih warna aksen yang tersedia untuk tema ini.'
			);
		}
		// Penolakan Block Bebas (Fase B): pesan server menyebut posisi
		// bidang/elemen mentah ("section bebas ke-2 elemen teks ke-3: …")
		// — petakan ke arahan konkret di editor bidang.
		const msg = err.message;
		if (msg.includes('block bebas maksimal')) {
			return (
				`Undangan sudah punya ${MAX_BANDS_PER_INVITATION} Block Bebas (maksimal per undangan). ` +
				'Hapus satu bidang bebas dulu, lalu simpan lagi.'
			);
		}
		const bandM = msg.match(/section bebas ke-(\d+)/);
		const bandPrefix = bandM ? `Block Bebas ke-${bandM[1]}: ` : 'Block Bebas: ';
		if (msg.includes('tumpang-tindih') && msg.includes('tombol')) {
			return (
				bandPrefix +
				'ada tombol yang tertutup elemen lain sehingga tidak bisa diklik tamu. ' +
				'Geser tombolnya atau elemen penutupnya — stiker dan pemisah boleh menimpa ' +
				'tombol karena hanya dekorasi — lalu simpan lagi.'
			);
		}
		const colorM = msg.match(/warna teks "(\w+)"/);
		if (colorM && msg.includes('tidak didefinisikan tema')) {
			return (
				bandPrefix +
				`warna teks “${colorM[1]}” tidak tersedia di tema ini. Buka elemen teks itu, ` +
				'pilih warna lain (Warna teks, Aksen, atau Samar), atau ganti tema yang ' +
				'menyediakan warna tersebut.'
			);
		}
		if (msg.includes('melebihi maksimal') && msg.includes('per bidang')) {
			return (
				bandPrefix +
				'elemennya melebihi 12 (maksimal per bidang). Hapus elemen yang tidak ' +
				'perlu di bidang itu, lalu simpan lagi.'
			);
		}
		if (
			msg.includes('keluar bidang') ||
			msg.includes('melebihi bidang') ||
			msg.includes('di bawah minimum')
		) {
			const elM = msg.match(/elemen (\w+) ke-(\d+)/);
			const elInfo = elM ? ` Elemen yang bermasalah: ${elM[1]} ke-${elM[2]} di bidang itu.` : '';
			return (
				bandPrefix +
				'ada elemen yang posisinya keluar bidang atau lebarnya di bawah minimum.' +
				elInfo +
				' Atur lewat stepper Posisi X (0–100), Posisi Y (0–95), dan Lebar ' +
				'(teks/gambar/pemisah minimal 10%, tombol minimal 30%; X + Lebar tidak ' +
				'boleh lebih dari 100).'
			);
		}
		return err.message;
	}

	async function saveSections() {
		saving = true;
		saveErr = '';
		saveMsg = '';
		try {
			const payload = sections.map((s) => ({
				type: s.type,
				variant: s.variant || 'default',
				enabled: s.enabled,
				config: s.config
			}));
			const out = activeVariantId
				? await api.updateVariantSections(id, activeVariantId, payload)
				: await api.updateSections(id, payload);
			sections = (out.items ?? []).sort((a, b) => a.position - b.position);
			sectionsDirty = false;
			lastEditTag = '';
			saveMsg = activeVariantId ? 'Section varian tersimpan (draf).' : 'Section tersimpan (draf).';
			await refreshPreview();
		} catch (err) {
			saveErr = friendlySectionSaveError(err);
		} finally {
			saving = false;
		}
	}

	// --- publish ---
	const publicUrl = $derived(
		invitation ? `${window.location.origin}/i/${invitation.slug}` : ''
	);
	async function doPublish() {
		publishBusy = true;
		publishMsg = '';
		saveErr = '';
		try {
			const res = await api.publishInvitation(id);
			invitation = res.invitation;
			versions = (await api.listVersions(id)).items ?? [];
			publishMsg = `Terbit! Versi ${res.version} (${(res.html_bytes / 1024).toFixed(1)} KB, render ${res.render_ms} ms).`;
			await refreshPreview();
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Publish gagal.';
		} finally {
			publishBusy = false;
		}
	}
	async function doSuspend() {
		publishBusy = true;
		try {
			invitation = await api.suspendInvitation(id);
			publishMsg = 'Undangan di-suspend — tautan publik tidak lagi tersaji.';
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Suspend gagal.';
		} finally {
			publishBusy = false;
		}
	}
	async function doResume() {
		publishBusy = true;
		try {
			invitation = await api.resumeInvitation(id);
			publishMsg = 'Undangan aktif kembali.';
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Resume gagal.';
		} finally {
			publishBusy = false;
		}
	}
	async function doUnpublish() {
		publishBusy = true;
		try {
			invitation = await api.unpublishInvitation(id);
			publishMsg = 'Undangan dikembalikan ke draf.';
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Unpublish gagal.';
		} finally {
			publishBusy = false;
		}
	}
	async function saveMeta() {
		saving = true;
		saveErr = '';
		saveMsg = '';
		try {
			invitation = await api.updateInvitationMeta(id, metaTitle.trim(), metaSlug.trim());
			saveMsg = 'Judul & slug tersimpan.';
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Gagal menyimpan judul/slug.';
		} finally {
			saving = false;
		}
	}
	async function doRollback(version: number) {
		publishBusy = true;
		try {
			const res = await api.rollbackVersion(id, version);
			invitation = res.invitation;
			versions = (await api.listVersions(id)).items ?? [];
			publishMsg = `Versi ${version} dipulihkan sebagai versi ${res.version}.`;
			await loadAll();
			await refreshPreview();
		} catch (err) {
			saveErr = err instanceof ApiError ? err.message : 'Rollback gagal.';
		} finally {
			publishBusy = false;
		}
	}

	// --- media tab ---
	async function onUploadFile(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		uploadErr = '';
		const vErr = validateFile(file);
		if (vErr) {
			uploadErr = vErr;
			return;
		}
		uploading = true;
		uploadProgress = 'Mereservasi…';
		try {
			const out = await uploadMedia(id, file, (p) => {
				uploadProgress =
					p.phase === 'upload'
						? `Mengunggah… ${p.percent}%`
						: p.phase === 'confirm'
							? 'Memvalidasi berkas…'
							: 'Mereservasi…';
			});
			const asset: LibraryAsset = {
				asset_id: out.asset_id,
				storage_key: out.storage_key,
				content_type: out.content_type,
				size_bytes: out.size_bytes,
				kind: out.content_type.startsWith('video/') ? 'video' : out.content_type.startsWith('audio/') ? 'audio' : 'image',
				created_at: new Date().toISOString()
			};
			library = [asset, ...library];
			saveLibrary(id, library);
			uploadProgress = '';
		} catch (err) {
			uploadErr = err instanceof ApiError ? err.message : 'Unggah gagal. Coba lagi.';
			uploadProgress = '';
		} finally {
			uploading = false;
		}
	}
	function removeFromLibrary(assetId: string) {
		library = library.filter((a) => a.asset_id !== assetId);
		saveLibrary(id, library);
	}

	const statusChip = $derived(
		invitation?.status === 'published'
			? 'chip-green'
			: invitation?.status === 'suspended'
				? 'chip-red'
				: 'chip-grey'
	);
	const statusLabel = $derived(
		invitation?.status === 'published'
			? 'Terbit'
			: invitation?.status === 'suspended'
				? 'Suspend'
				: invitation?.status === 'expired'
					? 'Kedaluwarsa'
					: 'Draf'
	);

	onMount(async () => {
		await loadAll();
		await loadThemes();
		await refreshPreview();
	});
</script>

<div class="page editor-page">
	<div class="page-head">
		<a href="/design" use:link class="small">← Semua undangan</a>
		{#if loading}
			<p class="muted" role="status">Memuat editor…</p>
		{:else if error}
			<div class="alert alert-error" role="alert">{error}</div>
		{:else if invitation}
			<h1>{invitation.title || 'Undangan'}</h1>
			<p class="muted small">
				<span class="chip {statusChip}">{statusLabel}</span>
				slug <code>{invitation.slug}</code> · versi {invitation.current_version}
				{#if invitation.published_at} · terbit {formatDateTime(invitation.published_at)}{/if}
				{#if quotaPkg} · paket {quotaPkg.name}{/if}
			</p>
		{/if}
	</div>

	{#if invitation}
		<!-- Tab -->
		<div class="tabs" role="tablist" aria-label="Bagian editor">
			<button role="tab" aria-selected={tab === 'data'} class:active={tab === 'data'} onclick={() => (tab = 'data')}>Data</button>
			<button role="tab" aria-selected={tab === 'sections'} class:active={tab === 'sections'} onclick={() => (tab = 'sections')}>Section</button>
			<button role="tab" aria-selected={tab === 'guests'} class:active={tab === 'guests'} onclick={() => (tab = 'guests')}>Tamu</button>
			<button role="tab" aria-selected={tab === 'media'} class:active={tab === 'media'} onclick={() => (tab = 'media')}>Media</button>
			<button role="tab" aria-selected={tab === 'publish'} class:active={tab === 'publish'} onclick={() => (tab = 'publish')}>Terbitkan</button>
		</div>

		{#if saveMsg}<div class="alert alert-ok" role="status">{saveMsg}</div>{/if}
		{#if saveErr}<div class="alert alert-error" role="alert">{saveErr}</div>{/if}

		<div class="editor-grid" class:preview-wide={device === 'desktop'}>
			<div class="editor-main">
				{#if tab === 'data'}
					{#if activeVariantId}
						<section class="card" aria-label="Timpaan data varian" style="margin-bottom: 1rem">
							<h2>Timpaan Data — Varian {variants.find((x) => x.id === activeVariantId)?.name ?? ''}</h2>
							<p class="small muted">
								Kamu sedang mengedit varian <strong>/{variants.find((x) => x.id === activeVariantId)?.key ?? ''}</strong>
								(pilih versi di tab Section). Isi hanya teks yang ingin DIBEDAKAN untuk segmen ini —
								kolom yang dikosongkan memakai data basis di bawah. Menyimpan di sini
								<strong>tidak pernah mengubah data basis</strong>. Acara, rekening, tema, dan musik
								tetap bersama untuk semua segmen.
							</p>
							{#if overrideErr}<div class="alert alert-error" role="alert">{overrideErr}</div>{/if}
							<div class="form-row">
								<div class="field">
									<label for="ov-brideName">Nama panggilan mempelai wanita (varian)</label>
									<input id="ov-brideName" type="text" value={variantOverride.brideName ?? ''} maxlength={60} placeholder={data.brideName ?? ''} oninput={(e) => overrideSet('brideName', (e.target as HTMLInputElement).value)} />
								</div>
								<div class="field">
									<label for="ov-groomName">Nama panggilan mempelai pria (varian)</label>
									<input id="ov-groomName" type="text" value={variantOverride.groomName ?? ''} maxlength={60} placeholder={data.groomName ?? ''} oninput={(e) => overrideSet('groomName', (e.target as HTMLInputElement).value)} />
								</div>
							</div>
							<div class="form-row">
								<div class="field">
									<label for="ov-brideFullName">Nama lengkap mempelai wanita (varian)</label>
									<input id="ov-brideFullName" type="text" value={variantOverride.brideFullName ?? ''} maxlength={120} placeholder={data.brideFullName ?? ''} oninput={(e) => overrideSet('brideFullName', (e.target as HTMLInputElement).value)} />
								</div>
								<div class="field">
									<label for="ov-groomFullName">Nama lengkap mempelai pria (varian)</label>
									<input id="ov-groomFullName" type="text" value={variantOverride.groomFullName ?? ''} maxlength={120} placeholder={data.groomFullName ?? ''} oninput={(e) => overrideSet('groomFullName', (e.target as HTMLInputElement).value)} />
								</div>
							</div>
							<div class="form-row">
								<div class="field">
									<label for="ov-brideParents">Orang tua mempelai wanita (varian)</label>
									<input id="ov-brideParents" type="text" value={variantOverride.brideParents ?? ''} maxlength={160} placeholder={data.brideParents ?? ''} oninput={(e) => overrideSet('brideParents', (e.target as HTMLInputElement).value)} />
								</div>
								<div class="field">
									<label for="ov-groomParents">Orang tua mempelai pria (varian)</label>
									<input id="ov-groomParents" type="text" value={variantOverride.groomParents ?? ''} maxlength={160} placeholder={data.groomParents ?? ''} oninput={(e) => overrideSet('groomParents', (e.target as HTMLInputElement).value)} />
								</div>
							</div>
							<div class="field">
								<label for="ov-quote">Kutipan / ayat (varian)</label>
								<textarea id="ov-quote" rows="2" value={variantOverride.quote ?? ''} maxlength={500} placeholder={data.quote ?? ''} oninput={(e) => overrideSet('quote', (e.target as HTMLTextAreaElement).value)}></textarea>
							</div>
							<div class="field">
								<label for="ov-quoteSource">Sumber kutipan (varian)</label>
								<input id="ov-quoteSource" type="text" value={variantOverride.quoteSource ?? ''} maxlength={120} placeholder={data.quoteSource ?? ''} oninput={(e) => overrideSet('quoteSource', (e.target as HTMLInputElement).value)} />
							</div>
							<div class="field">
								<label for="ov-closingText">Teks penutup (varian)</label>
								<textarea id="ov-closingText" rows="2" value={variantOverride.closingText ?? ''} maxlength={500} placeholder={data.closingText ?? ''} oninput={(e) => overrideSet('closingText', (e.target as HTMLTextAreaElement).value)}></textarea>
							</div>
							{#if dualLanguage}
								<div class="field">
									<label for="ov-en-quote">Kutipan EN (varian)</label>
									<textarea id="ov-en-quote" rows="2" value={variantOverride.en?.quote ?? ''} maxlength={500} oninput={(e) => overrideEnSet('quote', (e.target as HTMLTextAreaElement).value)}></textarea>
								</div>
								<div class="field">
									<label for="ov-en-closing">Teks penutup EN (varian)</label>
									<textarea id="ov-en-closing" rows="2" value={variantOverride.en?.closingText ?? ''} maxlength={500} oninput={(e) => overrideEnSet('closingText', (e.target as HTMLTextAreaElement).value)}></textarea>
								</div>
							{/if}
							<button class="btn btn-primary" type="button" onclick={saveVariantOverride} disabled={overrideBusy || !overrideDirty}>
								{overrideBusy ? 'Menyimpan…' : 'Simpan timpaan varian (draf)'}
							</button>
							<button class="btn btn-danger-ghost" type="button" onclick={clearVariantOverride} disabled={overrideBusy}>
								Hapus semua timpaan
							</button>
							{#if overrideDirty}<span class="small muted"> Ada perubahan timpaan belum tersimpan.</span>{/if}
						</section>
					{/if}
					<section class="card" aria-label="Data undangan">
						<h2>Mempelai</h2>
						<div class="form-row">
							<div class="field">
								<label for="brideName">Nama panggilan mempelai wanita</label>
								<input id="brideName" type="text" value={data.brideName ?? ''} maxlength={60} oninput={(e) => dataSet('brideName', (e.target as HTMLInputElement).value)} />
							</div>
							<div class="field">
								<label for="groomName">Nama panggilan mempelai pria</label>
								<input id="groomName" type="text" value={data.groomName ?? ''} maxlength={60} oninput={(e) => dataSet('groomName', (e.target as HTMLInputElement).value)} />
							</div>
						</div>
						<div class="form-row">
							<div class="field">
								<label for="brideFullName">Nama lengkap mempelai wanita</label>
								<input id="brideFullName" type="text" value={data.brideFullName ?? ''} maxlength={120} oninput={(e) => dataSet('brideFullName', (e.target as HTMLInputElement).value)} />
							</div>
							<div class="field">
								<label for="groomFullName">Nama lengkap mempelai pria</label>
								<input id="groomFullName" type="text" value={data.groomFullName ?? ''} maxlength={120} oninput={(e) => dataSet('groomFullName', (e.target as HTMLInputElement).value)} />
							</div>
						</div>
						<div class="form-row">
							<div class="field">
								<label for="brideParents">Orang tua mempelai wanita</label>
								<input id="brideParents" type="text" value={data.brideParents ?? ''} maxlength={160} placeholder="cth. Bapak Hartono & Ibu Hartini" oninput={(e) => dataSet('brideParents', (e.target as HTMLInputElement).value)} />
							</div>
							<div class="field">
								<label for="groomParents">Orang tua mempelai pria</label>
								<input id="groomParents" type="text" value={data.groomParents ?? ''} maxlength={160} placeholder="cth. Bapak Wijaya & Ibu Wijayanti" oninput={(e) => dataSet('groomParents', (e.target as HTMLInputElement).value)} />
							</div>
						</div>

						<h2>Kata-kata</h2>
						<div class="field">
							<label for="quote">Kutipan / ayat</label>
							<textarea id="quote" rows="2" value={data.quote ?? ''} maxlength={500} oninput={(e) => dataSet('quote', (e.target as HTMLTextAreaElement).value)}></textarea>
						</div>
						<div class="field">
							<label for="quoteSource">Sumber kutipan</label>
							<input id="quoteSource" type="text" value={data.quoteSource ?? ''} maxlength={120} oninput={(e) => dataSet('quoteSource', (e.target as HTMLInputElement).value)} />
						</div>
						<div class="field">
							<label for="closingText">Teks penutup</label>
							<textarea id="closingText" rows="2" value={data.closingText ?? ''} maxlength={500} oninput={(e) => dataSet('closingText', (e.target as HTMLTextAreaElement).value)}></textarea>
						</div>

						<h2>Acara</h2>
						{#each data.events ?? [] as ev, i (i)}
							<fieldset class="entry">
								<legend>{eventKindLabel(ev.kind)} {i + 1}</legend>
								<div class="form-row">
									<div class="field">
										<label for="ev-{i}-kind">Jenis acara</label>
										<select id="ev-{i}-kind" value={ev.kind} onchange={(e) => setEvent(i, { kind: (e.target as HTMLSelectElement).value as InvitationEvent['kind'] })}>
											<option value="akad">Akad</option>
											<option value="resepsi">Resepsi</option>
											<option value="ngunduh">Ngunduh Mantu</option>
											<option value="lainnya">Lainnya</option>
										</select>
									</div>
									<div class="field">
										<label for="ev-{i}-venue">Tempat</label>
										<input id="ev-{i}-venue" type="text" value={ev.venue} maxlength={160} oninput={(e) => setEvent(i, { venue: (e.target as HTMLInputElement).value })} />
									</div>
								</div>
								<div class="form-row">
									<div class="field">
										<label for="ev-{i}-date">Tanggal</label>
										<input id="ev-{i}-date" type="date" value={ev.date ?? ''} oninput={(e) => setEvent(i, { date: (e.target as HTMLInputElement).value })} />
									</div>
									<div class="field">
										<label for="ev-{i}-time">Jam</label>
										<input id="ev-{i}-time" type="time" value={ev.time ?? ''} oninput={(e) => setEvent(i, { time: (e.target as HTMLInputElement).value })} />
									</div>
								</div>
								<div class="field">
									<label for="ev-{i}-addr">Alamat</label>
									<input id="ev-{i}-addr" type="text" value={ev.address ?? ''} maxlength={300} oninput={(e) => setEvent(i, { address: (e.target as HTMLInputElement).value })} />
								</div>
								<div class="field">
									<label for="ev-{i}-maps">Tautan Google Maps (https)</label>
									<input id="ev-{i}-maps" type="url" value={ev.mapsUrl ?? ''} maxlength={500} placeholder="https://maps.google.com/?q=…" oninput={(e) => setEvent(i, { mapsUrl: (e.target as HTMLInputElement).value })} />
								</div>
								<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => removeEvent(i)}>Hapus acara ini</button>
							</fieldset>
						{/each}
						<button class="btn btn-ghost btn-sm" type="button" onclick={addEvent} disabled={(data.events ?? []).length >= 8}>
							+ Tambah acara ({(data.events ?? []).length} / 8)
						</button>

						<h2>Amplop Digital</h2>
						<p class="small muted">
							Rekening ditampilkan publik di undangan. Perubahan rekening akan meminta
							verifikasi ulang (re-auth) begitu fitur keamanannya rilis — untuk sekarang
							perubahan langsung tersimpan.
						</p>
						{#each data.accounts ?? [] as acc, i (i)}
							<fieldset class="entry">
								<legend>Rekening {i + 1}</legend>
								<div class="form-row">
									<div class="field">
										<label for="acc-{i}-bank">Bank / e-wallet</label>
										<input id="acc-{i}-bank" type="text" value={acc.bank} maxlength={40} oninput={(e) => setAccount(i, { bank: (e.target as HTMLInputElement).value })} />
									</div>
									<div class="field">
										<label for="acc-{i}-holder">Nama pemilik</label>
										<input id="acc-{i}-holder" type="text" value={acc.holder} maxlength={80} oninput={(e) => setAccount(i, { holder: (e.target as HTMLInputElement).value })} />
									</div>
								</div>
								<div class="field">
									<label for="acc-{i}-num">Nomor rekening</label>
									<input id="acc-{i}-num" type="text" value={acc.number} maxlength={40} inputmode="numeric" oninput={(e) => setAccount(i, { number: (e.target as HTMLInputElement).value })} />
								</div>
								<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => removeAccount(i)}>Hapus rekening ini</button>
							</fieldset>
						{/each}
						<button class="btn btn-ghost btn-sm" type="button" onclick={addAccount} disabled={(data.accounts ?? []).length >= 4}>
							+ Tambah rekening ({(data.accounts ?? []).length} / 4)
						</button>

						<h2>Tampilan</h2>
						<div class="field">
							<label for="themeSlug">Tema</label>
							<select id="themeSlug" value={data.themeSlug ?? 'arunika'} onchange={(e) => dataSet('themeSlug', (e.target as HTMLSelectElement).value)}>
								{#each themeOptions as t (t.slug)}
									<option value={t.slug}>{t.name} — {t.desc}</option>
								{/each}
							</select>
							<p class="hint">Daftar tema dari katalog server ({themeOptions.length} tema). Busana karakter mengikuti tema otomatis.</p>
						</div>
						<div class="field">
							<label for="motionPreset">Preset gerak</label>
							<select id="motionPreset" value={data.motionPreset ?? 'lembut'} onchange={(e) => dataSet('motionPreset', (e.target as HTMLSelectElement).value as InvitationData['motionPreset'])}>
								{#each MOTION_PRESETS as m (m.value)}
									<option value={m.value}>{m.label} — {m.desc}</option>
								{/each}
							</select>
						</div>
						<div class="field">
							<label for="musicUrl">Musik latar (URL MP3, https)</label>
							<input id="musicUrl" type="url" value={data.musicUrl ?? ''} maxlength={500} placeholder="https://…" oninput={(e) => dataSet('musicUrl', (e.target as HTMLInputElement).value)} />
							<p class="hint">Musik tidak diputar otomatis dengan suara; tamu menekan tombol putar.</p>
						</div>

						{#if dualLanguage}
							<h2>Bahasa Inggris (paketmu mendukung dual language)</h2>
							<div class="field">
								<label for="en-quote">Kutipan (EN)</label>
								<textarea id="en-quote" rows="2" value={data.en?.quote ?? ''} maxlength={500} oninput={(e) => dataSet('en', { ...(data.en ?? {}), quote: (e.target as HTMLTextAreaElement).value })}></textarea>
							</div>
							<div class="field">
								<label for="en-closing">Teks penutup (EN)</label>
								<textarea id="en-closing" rows="2" value={data.en?.closingText ?? ''} maxlength={500} oninput={(e) => dataSet('en', { ...(data.en ?? {}), closingText: (e.target as HTMLTextAreaElement).value })}></textarea>
							</div>
						{/if}

						<button class="btn btn-primary" type="button" onclick={saveData} disabled={saving || !dataDirty}>
							{saving ? 'Menyimpan…' : 'Simpan data (draf)'}
						</button>
						{#if dataDirty}<span class="small muted"> Ada perubahan belum tersimpan.</span>{/if}
					</section>
				{:else if tab === 'sections'}
					<section class="card" aria-label="Editor section">
						<h2>Section Undangan ({sections.length})</h2>
						<p class="small muted">
							Urutkan dengan menyeret pegangan ☰ (di komputer) atau tombol naik/turun
							(aman di HP), duplikat section, matikan yang tidak diperlukan, atau tambah
							block baru. Tampilan tiap section (perataan, jarak, warna aksen, judul)
							diatur di grup <strong>Atur Tampilan</strong> di dalam section-nya.
							Perubahan tersimpan sebagai draf — tamu hanya melihat hasil setelah Publish.
						</p>
						<div class="undo-bar">
							<button class="btn btn-ghost btn-sm" type="button" onclick={undoSections} disabled={undoStack.length === 0}>
								↩ Urungkan
							</button>
							<button class="btn btn-ghost btn-sm" type="button" onclick={redoSections} disabled={redoStack.length === 0}>
								↪ Ulangi
							</button>
							<span class="small muted">Urungkan/Ulangi berlaku untuk perubahan section sesi ini.</span>
						</div>

						<!-- Split Invitation: pemilih varian segmen -->
						<div class="variant-bar">
							<label for="variant-pick"><strong>Versi untuk segmen:</strong></label>
							<select
								id="variant-pick"
								value={activeVariantId}
								disabled={variantBusy || sectionsDirty}
								onchange={(e) => switchVariant((e.currentTarget as HTMLSelectElement).value)}
							>
								<option value="">Basis (semua tamu tanpa varian)</option>
								{#each variants as v (v.id)}
									<option value={v.id}>{v.name} (/{v.key})</option>
								{/each}
							</select>
							{#if activeVariantId}
								<button class="btn btn-danger-ghost btn-sm" type="button" onclick={deleteActiveVariant} disabled={variantBusy}>
									Hapus varian ini
								</button>
							{/if}
							{#if sectionsDirty}<span class="small muted">Simpan section dulu untuk berpindah versi.</span>{/if}
							<p class="small muted" style="margin: 0.25rem 0 0">
								Varian = salinan section untuk segmen tamu tertentu (mis. keluarga vs
								teman), plus timpaan teks inti per varian yang diatur di tab Data
								saat varian ini aktif. Tetapkan tamu ke varian di tab Tamu atau
								lewat kolom <code>varian</code> pada impor CSV; publish merender
								semua varian sekaligus.
							</p>
							<div class="variant-new">
								<input
									type="text"
									placeholder="kunci: keluarga"
									bind:value={newVariantKey}
									maxlength="30"
									aria-label="Kunci varian baru"
								/>
								<input
									type="text"
									placeholder="Nama: Keluarga Besar"
									bind:value={newVariantName}
									maxlength="80"
									aria-label="Nama varian baru"
								/>
								<button class="btn btn-ghost btn-sm" type="button" onclick={createVariant} disabled={variantBusy}>
									+ Buat varian (salin dari basis)
								</button>
							</div>
							{#if variantErr}<div class="alert alert-error" role="alert">{variantErr}</div>{/if}
						</div>
						{#each sections as sec, i (sec.id)}
							<details
								class="section-item"
								class:drop-target={dragOver === i && dragFrom !== null && dragFrom !== i}
								open={i === 0}
								ondragover={(e) => onSectionDragOver(e, i)}
								ondrop={(e) => onSectionDrop(e, i)}
								ondragleave={() => {
									if (dragOver === i) dragOver = null;
								}}
							>
								<summary>
									<span class="sec-title">{i + 1}. {sectionLabel(sec.type)}</span>
									{#if !sec.enabled}<span class="chip chip-grey">Nonaktif</span>{/if}
								</summary>
								<div class="sec-actions">
									<button
										class="btn btn-ghost btn-sm drag-handle"
										type="button"
										draggable="true"
										title="Seret untuk mengurutkan (atau pakai tombol Naik/Turun)"
										aria-label="Seret untuk mengurutkan section {sectionLabel(sec.type)}"
										ondragstart={(e) => onSectionDragStart(e, i)}
										ondragend={onSectionDragEnd}
									>☰ Seret</button>
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => moveSection(i, -1)} disabled={i === 0}>↑ Naik</button>
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => moveSection(i, 1)} disabled={i === sections.length - 1}>↓ Turun</button>
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => duplicateSection(i)}>Duplikat</button>
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => toggleSection(i)}>
										{sec.enabled ? 'Nonaktifkan' : 'Aktifkan'}
									</button>
									<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => removeSection(i)}>Hapus</button>
								</div>
								{#if sec.type === 'bebas'}
									<FreeBandEditor
										config={sec.config}
										invitationId={id}
										{galleryQuota}
										{sectionAssetIds}
										extraColors={accentChoices
											.filter((a) => a.key === 'sogan' || a.key === 'redup')
											.map((a) => a.key)}
										onChange={(cfg) => updateSectionConfig(i, cfg)}
									/>
									<DisplayForm
										config={sec.config}
										accents={accentChoices}
										showTitles={false}
										idPrefix="disp-{sec.id}"
										onChange={(cfg) => updateSectionConfig(i, cfg)}
									/>
								{:else if SECTION_TYPE_MAP[sec.type]}
									<SectionForm
										def={SECTION_TYPE_MAP[sec.type]}
										config={sec.config}
										invitationId={id}
										{galleryQuota}
										{videoQuota}
										{sectionAssetIds}
										onChange={(cfg) => updateSectionConfig(i, cfg)}
									/>
									<DisplayForm
										config={sec.config}
										accents={accentChoices}
										showTitles={TITLED_SECTION_TYPES.includes(sec.type)}
										idPrefix="disp-{sec.id}"
										onChange={(cfg) => updateSectionConfig(i, cfg)}
									/>
								{:else}
									<p class="small muted">Tipe section “{sec.type}” tidak dikenal editor ini.</p>
								{/if}
							</details>
						{/each}

						<div class="add-section">
							<label for="add-type">Tambah block</label>
							<div class="add-row">
								<select id="add-type" bind:value={addType}>
									<option value="">— pilih tipe block —</option>
									{#each SECTION_TYPES.filter((t) => !sections.some((s) => s.type === t.type) || ['character', 'video', 'mixed-gallery', 'story', 'bebas'].includes(t.type)) as t (t.type)}
										<option value={t.type}>{t.label} — {t.desc}</option>
									{/each}
								</select>
								<button class="btn btn-ghost" type="button" onclick={addSection} disabled={!addType}>+ Tambah</button>
							</div>
							{#if addErr}<div class="alert alert-error" role="alert">{addErr}</div>{/if}
							<p class="hint">Karakter animasi maksimal 3 per undangan; Block Bebas maksimal {MAX_BANDS_PER_INVITATION} per undangan (sekarang {bebasCount}); video mengikuti kuota paket ({videoQuota}); live streaming butuh paket Tingkat 2+.</p>
						</div>

						<button class="btn btn-primary" type="button" onclick={saveSections} disabled={saving || !sectionsDirty}>
							{saving ? 'Menyimpan…' : 'Simpan section (draf)'}
						</button>
						{#if sectionsDirty}<span class="small muted"> Ada perubahan belum tersimpan.</span>{/if}
					</section>
				{:else if tab === 'guests'}
					<GuestManager invitationId={id} />
				{:else if tab === 'media'}
					<section class="card" aria-label="Pustaka media">
						<h2>Pustaka Media</h2>
						<p class="small muted">
							Galeri: {galleryQuota === null ? 'tanpa batas' : `${usage.images} / ${galleryQuota} foto terpakai`} ·
							Video: {usage.videos} / {videoQuota} terpakai.
							Hitungan dari perangkat ini + aset yang dirujuk section; kuota final
							ditegakkan server saat unggah. SVG ditolak; foto maks 10 MB, video maks
							100 MB, audio maks 10 MB.
						</p>
						{#if uploadErr}<div class="alert alert-error" role="alert">{uploadErr}</div>{/if}
						<div class="upload-row">
							<input type="file" accept={ACCEPT_ATTR} onchange={onUploadFile} disabled={uploading} aria-label="Unggah berkas media" />
							{#if uploading}<span class="small muted" role="status">{uploadProgress}</span>{/if}
						</div>
						{#if library.length === 0}
							<p class="empty-note">Belum ada aset di pustaka perangkat ini. Unggah foto/video di atas, lalu pilih dari form section.</p>
						{:else}
							<div class="media-grid">
								{#each library as a (a.asset_id)}
									<div class="media-cell">
										<span class="media-thumb"><AssetThumb assetId={a.asset_id} storageKey={a.storage_key} contentType={a.content_type} /></span>
										<span class="media-meta">{a.kind === 'video' ? 'Video' : a.kind === 'audio' ? 'Audio' : 'Foto'} · {formatBytes(a.size_bytes)}</span>
										<button class="btn btn-ghost btn-sm" type="button" onclick={() => removeFromLibrary(a.asset_id)}>
											Hapus dari pustaka
										</button>
									</div>
								{/each}
							</div>
							<p class="small muted">
								“Hapus dari pustaka” hanya menghapus catatan di perangkat ini — aset di
								server tetap ada (dan tetap bisa dirujuk lewat ID-nya) sampai dibersihkan
								otomatis bila tidak tervalidasi.
							</p>
						{/if}
					</section>
				{:else if tab === 'publish'}
					<section class="card" aria-label="Terbitkan">
						<h2>Terbitkan Undangan</h2>
						<p>
							Status saat ini: <span class="chip {statusChip}">{statusLabel}</span>
							{#if invitation.current_version > 0} · versi terbit {invitation.current_version}{/if}
						</p>
						{#if invitation.status === 'published'}
							<p>
								Tautan publik:
								<a href={publicUrl} target="_blank" rel="noopener">{publicUrl}</a>
							</p>
							<p class="small muted">
								OG image: <a href="{publicUrl}/og.png" target="_blank" rel="noopener">{publicUrl}/og.png</a>
							</p>
						{:else}
							<p class="small muted">
								Tautan publik (belum aktif): <code>{publicUrl}</code> —
								alamat ini baru bisa dibuka setelah undangan diterbitkan.
								Selama masih {invitation.status === 'suspended' ? 'di-suspend' : 'draf'},
								tamu yang membukanya hanya akan melihat halaman tidak ditemukan.
							</p>
						{/if}
						{#if publishMsg}<div class="alert alert-ok" role="status">{publishMsg}</div>{/if}
						<div class="publish-actions">
							<button class="btn btn-primary" type="button" onclick={doPublish} disabled={publishBusy}>
								{publishBusy ? 'Menerbitkan…' : invitation.status === 'published' ? 'Terbitkan ulang (versi baru)' : 'Publish'}
							</button>
							{#if invitation.status === 'published'}
								<button class="btn btn-ghost" type="button" onclick={doSuspend} disabled={publishBusy}>Suspend</button>
								<button class="btn btn-ghost" type="button" onclick={doUnpublish} disabled={publishBusy}>Kembalikan ke draf</button>
							{/if}
							{#if invitation.status === 'suspended'}
								<button class="btn btn-ghost" type="button" onclick={doResume} disabled={publishBusy}>Aktifkan kembali</button>
							{/if}
						</div>
						<p class="small muted">
							Publish merender ulang snapshot dari draf terbaru, menyimpan versi baru,
							dan membersihkan cache. Suspend menonaktifkan tautan publik tanpa
							menghapus draf.
						</p>
					</section>

					<section class="card" aria-label="Judul dan slug" style="margin-top: 1rem">
						<h2>Judul & Slug</h2>
						<div class="field">
							<label for="meta-title">Judul undangan</label>
							<input id="meta-title" type="text" bind:value={metaTitle} maxlength={160} />
						</div>
						<div class="field">
							<label for="meta-slug">Slug (alamat publik)</label>
							<input id="meta-slug" type="text" bind:value={metaSlug} maxlength={40} />
							<p class="hint">Huruf kecil, angka, dan strip (3–40 karakter). Beberapa slug dicadangkan sistem dan akan ditolak server. Mengganti slug membersihkan cache alamat lama.</p>
						</div>
						<button class="btn btn-ghost" type="button" onclick={saveMeta} disabled={saving}>Simpan judul & slug</button>
					</section>

					<section class="card" aria-label="Riwayat versi" style="margin-top: 1rem">
						<h2>Riwayat Versi ({versions.length})</h2>
						{#if versions.length === 0}
							<p class="empty-note">Belum ada versi terbit.</p>
						{:else}
							<ul class="version-list">
								{#each versions as v (v.version)}
									<li>
										<span>Versi {v.version} · {formatDateTime(v.created_at)}</span>
										{#if v.version !== invitation.current_version}
											<button class="btn btn-ghost btn-sm" type="button" onclick={() => doRollback(v.version)} disabled={publishBusy}>
												Pulihkan versi ini
											</button>
										{:else}
											<span class="chip chip-green">Aktif</span>
										{/if}
									</li>
								{/each}
							</ul>
						{/if}
					</section>
				{/if}
			</div>

			<!-- Pratinjau -->
			<aside class="preview-pane" aria-label="Pratinjau undangan">
				<div class="preview-head">
					<h2>Pratinjau</h2>
					<div class="preview-controls">
						<button
							class="btn btn-ghost btn-sm"
							class:active={device === 'phone'}
							type="button"
							onclick={() => (device = 'phone')}
							aria-pressed={device === 'phone'}
						>HP</button>
						<button
							class="btn btn-ghost btn-sm"
							class:active={device === 'desktop'}
							type="button"
							onclick={() => (device = 'desktop')}
							aria-pressed={device === 'desktop'}
						>Desktop</button>
						<button class="btn btn-ghost btn-sm" type="button" onclick={refreshPreview} disabled={previewLoading}>
							{previewLoading ? 'Memuat…' : '↻ Segarkan'}
						</button>
					</div>
				</div>
				<p class="small muted">
					Render sungguhan dari renderer Go (sama dengan yang diterbitkan).
					{previewSize > 0 ? `Ukuran HTML: ${(previewSize / 1024).toFixed(1)} KB.` : ''}
					{#if device === 'phone'}
						Mode HP: lebar 390px, seperti di ponsel tamu.
					{:else}
						Mode Desktop: lebar penuh. Undangan memang dirancang satu kolom
						terpusat (maks 560px) di atas latar tema — persis seperti ini
						tamu desktop melihatnya.
					{/if}
				</p>
				{#if previewErr}
					<div class="alert alert-error" role="alert">{previewErr}</div>
				{:else if previewHtml}
					<div class="preview-frame" class:phone={device === 'phone'} class:desktop={device === 'desktop'}>
						<iframe title="Pratinjau undangan" srcdoc={previewHtml}></iframe>
					</div>
				{:else}
					<p class="muted" role="status">Memuat pratinjau…</p>
				{/if}
				<div class="preview-public">
					{#if invitation.status === 'published'}
						<a class="btn btn-ghost btn-sm" href={publicUrl} target="_blank" rel="noopener">
							Buka halaman publik ↗
						</a>
					{:else if invitation.status === 'suspended'}
						<p class="small muted">
							Undangan sedang di-suspend — halaman publik nonaktif sampai
							diaktifkan kembali.
						</p>
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => (tab = 'publish')}>
							Ke tab Terbitkan
						</button>
					{:else if invitation.status === 'expired'}
						<p class="small muted">Undangan kedaluwarsa — halaman publik sudah tidak aktif.</p>
					{:else}
						<p class="small muted">
							Undangan masih draf — halaman publik belum aktif (tautannya
							akan menjawab 404). Terbitkan dulu untuk bisa membukanya.
						</p>
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => (tab = 'publish')}>
							Ke tab Terbitkan
						</button>
					{/if}
				</div>
			</aside>
		</div>
	{/if}
</div>

<style>
	.editor-page {
		max-width: 1280px;
	}
	.tabs {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		margin-bottom: 1rem;
	}
	.tabs button {
		min-height: 44px;
		padding: 0.5rem 1rem;
		border-radius: var(--radius-chip);
		border: 1.5px solid var(--border);
		background: var(--surface);
		color: var(--ink-muted);
		font-weight: 700;
	}
	.tabs button.active {
		background: var(--pinus);
		border-color: var(--pinus);
		color: #fff;
	}
	.editor-grid {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 420px;
		gap: 1.25rem;
		align-items: start;
	}
	@media (max-width: 1020px) {
		.editor-grid {
			grid-template-columns: 1fr;
		}
	}
	.editor-main {
		min-width: 0;
	}
	.form-row {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0 1rem;
	}
	@media (max-width: 640px) {
		.form-row {
			grid-template-columns: 1fr;
		}
	}
	.card h2 {
		margin-top: 1.4rem;
	}
	.card h2:first-child {
		margin-top: 0;
	}
	.card select,
	.card textarea {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.card textarea {
		resize: vertical;
	}
	.entry {
		border: 1px solid var(--border);
		border-radius: 12px;
		padding: 0.8rem;
		margin: 0 0 0.8rem;
	}
	.entry legend {
		font-weight: 700;
		font-size: 0.9rem;
		color: var(--pinus);
		padding: 0 0.4rem;
	}
	.section-item {
		border: 1px solid var(--border);
		border-radius: 12px;
		padding: 0.7rem 0.9rem;
		margin-bottom: 0.7rem;
		background: var(--surface);
	}
	.section-item summary {
		cursor: pointer;
		min-height: 44px;
		display: flex;
		align-items: center;
		gap: 0.6rem;
		font-weight: 700;
		color: var(--pinus);
	}
	.sec-title {
		flex: 1;
	}
	.sec-actions {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		margin: 0.6rem 0 0.9rem;
	}
	.undo-bar {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		align-items: center;
		margin-bottom: 0.9rem;
	}
	.drag-handle {
		cursor: grab;
		touch-action: none;
	}
	.drag-handle:active {
		cursor: grabbing;
	}
	.section-item.drop-target {
		outline: 2px dashed var(--pinus);
		outline-offset: 2px;
	}
	.variant-bar {
		border: 1px dashed var(--border, #ccc);
		border-radius: 0.5rem;
		padding: 0.75rem;
		margin: 0.75rem 0 1rem;
	}
	.variant-bar select {
		margin: 0 0.5rem;
	}
	.variant-new {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
		margin-top: 0.5rem;
	}
	.variant-new input {
		flex: 1;
		min-width: 140px;
	}
	.add-section {
		margin: 1rem 0;
	}
	.add-row {
		display: flex;
		gap: 0.6rem;
		flex-wrap: wrap;
	}
	.add-row select {
		flex: 1;
		min-width: 220px;
	}
	.preview-pane {
		position: sticky;
		top: 1rem;
	}
	@media (max-width: 1020px) {
		.preview-pane {
			position: static;
		}
	}
	.preview-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		flex-wrap: wrap;
	}
	.preview-head h2 {
		margin: 0;
	}
	.preview-controls {
		display: flex;
		gap: 0.4rem;
	}
	.preview-controls .btn.active {
		background: var(--pinus);
		color: #fff;
		border-color: var(--pinus);
	}
	.preview-frame {
		border: 1px solid var(--border);
		border-radius: 16px;
		overflow: hidden;
		background: #fff;
		box-shadow: var(--shadow-card);
		margin: 0 auto;
		width: 100%;
	}
	.preview-frame.phone {
		max-width: 390px;
	}
	.preview-frame.desktop {
		max-width: none;
	}
	.preview-frame iframe {
		display: block;
		width: 100%;
		height: 72svh;
		border: 0;
	}
	.preview-frame.desktop iframe {
		height: 78svh;
	}
	/* Mode Desktop: panel pratinjau melebar mengisi seluruh lebar editor
	   (keluar dari kolom 420px) agar lebarnya seperti jendela tamu desktop. */
	.editor-grid.preview-wide {
		grid-template-columns: minmax(0, 1fr);
	}
	.editor-grid.preview-wide .preview-pane {
		position: static;
	}
	.preview-public {
		margin-top: 0.8rem;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.5rem;
	}
	.preview-public p {
		margin: 0;
	}
	.upload-row {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		margin: 0.8rem 0 1rem;
	}
	.upload-row input[type='file'] {
		min-height: 44px;
	}
	.media-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
		gap: 0.9rem;
	}
	.media-cell {
		border: 1px solid var(--border);
		border-radius: 12px;
		overflow: hidden;
		background: var(--surface);
		padding-bottom: 0.6rem;
	}
	.media-thumb {
		display: block;
		aspect-ratio: 1;
		overflow: hidden;
	}
	.media-meta {
		display: block;
		font-size: 0.82rem;
		color: var(--ink-muted);
		padding: 0.5rem 0.6rem 0.4rem;
	}
	.media-cell .btn {
		margin: 0 0.6rem;
	}
	.publish-actions {
		display: flex;
		gap: 0.6rem;
		flex-wrap: wrap;
		margin: 0.8rem 0;
	}
	.version-list {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.version-list li {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		padding: 0.6rem 0;
		border-bottom: 1px solid var(--border);
	}
	.version-list li:last-child {
		border-bottom: none;
	}
</style>
