<!-- Editor bidang Block Bebas (Fase B, design/editor-evolution.md §4.3).
     Bidang pratinjau berasio tetap: elemen bisa DI-SERET (pointer events,
     snap 5% yang disengaja) dan diatur presisi lewat stepper angka —
     dua jalur mengedit data persen yang sama; tidak ada aksi yang hanya
     bisa lewat seret. Pratinjau di sini pendekatan dekat; vonis akhir
     tetap pratinjau render Go sungguhan di editor. Perubahan diteruskan
     ke induk lewat onChange(config) — penyimpanan tetap tombol Simpan
     section di induk, lewat jalur simpan yang sama seperti section lain. -->
<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		BAND_MAX_Y,
		GAMBAR_BORDER_OPTIONS,
		GAMBAR_RADIUS_OPTIONS,
		KIND_LABELS,
		MAX_BAND_ELEMENTS,
		PEMISAH_STYLE_OPTIONS,
		RATIO_ASPECT,
		RATIO_OPTIONS,
		STIKER_SETS,
		STIKER_SIZE_OPTIONS,
		TEKS_ALIGN_OPTIONS,
		TEKS_COLOR_BASE,
		TEKS_COLOR_SWATCH,
		TEKS_FONT_OPTIONS,
		TEKS_SIZE_OPTIONS,
		TOMBOL_STYLE_OPTIONS,
		clampBebasElement,
		effWidth,
		elementName,
		hasWidth,
		minWidth,
		newBebasElement,
		parseElements,
		snap5,
		type BebasElement,
		type BebasKind
	} from '../bebas';
	import { POSE_OPTIONS } from '../sections';
	import MediaPicker from './MediaPicker.svelte';
	import AssetThumb from './AssetThumb.svelte';
	import Stepper from './Stepper.svelte';

	interface Props {
		config: Record<string, unknown>;
		invitationId: string;
		galleryQuota: number | null;
		sectionAssetIds: string[];
		/** Kunci warna swatch ekstra (sogan/redup) yang didefinisikan tema aktif. */
		extraColors?: string[];
		onChange: (config: Record<string, unknown>) => void;
	}
	let { config, invitationId, galleryQuota, sectionAssetIds, extraColors = [], onChange }: Props =
		$props();

	const uid = 'fb-' + Math.random().toString(36).slice(2, 8);

	const elements = $derived(parseElements(config));
	const ratio = $derived(
		typeof config.ratio === 'string' && RATIO_ASPECT[config.ratio] ? config.ratio : 'potret'
	);
	const surface = $derived(typeof config.surface === 'string' ? config.surface : 'dasar');
	const full = $derived(elements.length >= MAX_BAND_ELEMENTS);

	let selected = $state(0);
	const selIdx = $derived(
		elements.length === 0 ? -1 : Math.min(selected, elements.length - 1)
	);
	const sel = $derived(selIdx >= 0 ? elements[selIdx] : null);

	// Pilihan warna teks: kunci dasar selalu ada; sogan/redup hanya bila
	// tema mendefinisikannya (server menolak sisanya) — nilai tersimpan
	// yang tidak tersedia tetap ditampilkan sebagai penanda tidak-valid.
	const colorOptions = $derived.by(() => {
		const opts = [...TEKS_COLOR_BASE];
		for (const o of TEKS_COLOR_SWATCH) {
			if (extraColors.includes(o.value)) opts.push(o);
			else if (sel?.kind === 'teks' && sel.color === o.value) {
				opts.push({ value: o.value, label: `${o.label} (tidak tersedia di tema ini)` });
			}
		}
		return opts;
	});

	function emitElements(next: BebasElement[]) {
		onChange({ ...config, elements: next });
	}
	function replaceEl(i: number, el: BebasElement) {
		emitElements(elements.map((e, j) => (j === i ? clampBebasElement(el) : e)));
	}
	function patchEl(i: number, patch: Partial<BebasElement>) {
		const cur = elements[i];
		if (!cur) return;
		replaceEl(i, { ...cur, ...patch });
	}
	function setBand(key: 'ratio' | 'surface', value: string) {
		onChange({ ...config, [key]: value });
	}

	// --- tambah / duplikat / hapus / layer / sembunyi ---
	let pickerFor = $state<'add' | 'replace' | null>(null);

	function addElement(kind: BebasKind) {
		if (full) return;
		if (kind === 'gambar') {
			// Gambar wajib assetId sah: tambah selalu lewat pemilih media.
			pickerFor = 'add';
			return;
		}
		emitElements([...elements, newBebasElement(kind)]);
		selected = elements.length;
	}
	function onPickGambar(ids: string[]) {
		const assetId = ids[0];
		if (assetId) {
			if (pickerFor === 'add') {
				emitElements([...elements, newBebasElement('gambar', assetId)]);
				selected = elements.length;
			} else if (pickerFor === 'replace' && selIdx >= 0) {
				patchEl(selIdx, { assetId });
			}
		}
		pickerFor = null;
	}
	function duplicateEl(i: number) {
		if (full) return;
		const src = elements[i];
		if (!src) return;
		const copy = JSON.parse(JSON.stringify(src)) as BebasElement;
		emitElements([...elements.slice(0, i + 1), copy, ...elements.slice(i + 1)]);
		selected = i + 1;
	}
	function removeEl(i: number) {
		emitElements(elements.filter((_, j) => j !== i));
		if (selected >= elements.length - 1) selected = Math.max(0, elements.length - 2);
	}
	function moveEl(i: number, dir: -1 | 1) {
		const j = i + dir;
		if (j < 0 || j >= elements.length) return;
		const next = [...elements];
		[next[i], next[j]] = [next[j], next[i]];
		emitElements(next);
		selected = j;
	}

	// --- seret (pointer events) + tarik tepi kanan untuk lebar ---
	let fieldEl = $state<HTMLDivElement | null>(null);
	interface DragState {
		i: number;
		mode: 'move' | 'resize';
		startX: number;
		startY: number;
		origX: number;
		origY: number;
		origW: number;
	}
	let drag: DragState | null = null;

	function beginDrag(e: PointerEvent, i: number, mode: 'move' | 'resize') {
		const el = elements[i];
		if (!el) return;
		selected = i;
		drag = {
			i,
			mode,
			startX: e.clientX,
			startY: e.clientY,
			origX: el.x,
			origY: el.y,
			origW: el.w ?? 0
		};
		window.addEventListener('pointermove', onDragMove);
		window.addEventListener('pointerup', endDrag, { once: true });
		e.preventDefault();
	}
	function onDragMove(e: PointerEvent) {
		if (!drag || !fieldEl) return;
		const rect = fieldEl.getBoundingClientRect();
		if (rect.width <= 0 || rect.height <= 0) return;
		const dx = ((e.clientX - drag.startX) / rect.width) * 100;
		const dy = ((e.clientY - drag.startY) / rect.height) * 100;
		if (drag.mode === 'move') {
			patchEl(drag.i, { x: snap5(drag.origX + dx), y: snap5(drag.origY + dy) });
		} else {
			patchEl(drag.i, { w: snap5(drag.origW + dx) });
		}
	}
	function endDrag() {
		drag = null;
		window.removeEventListener('pointermove', onDragMove);
	}
	onDestroy(() => {
		window.removeEventListener('pointermove', onDragMove);
		window.removeEventListener('pointerup', endDrag);
	});

	// --- stiker: tepat satu dari set / pose ---
	function setStikerSource(i: number, source: 'set' | 'pose') {
		const cur = elements[i];
		if (!cur) return;
		const next = { ...cur };
		if (source === 'set') {
			delete next.pose;
			if (!next.set) next.set = 'floral';
		} else {
			delete next.set;
			if (!next.pose) next.pose = 'sapa';
		}
		replaceEl(i, next);
	}
</script>

<div class="free-band">
	<div class="band-settings">
		<div class="field">
			<label for="{uid}-ratio">Rasio bidang</label>
			<select
				id="{uid}-ratio"
				value={ratio}
				onchange={(e) => setBand('ratio', (e.currentTarget as HTMLSelectElement).value)}
			>
				{#each RATIO_OPTIONS as opt (opt.value)}
					<option value={opt.value}>{opt.label}</option>
				{/each}
			</select>
		</div>
		<div class="field">
			<label for="{uid}-surface">Latar bidang</label>
			<select
				id="{uid}-surface"
				value={surface}
				onchange={(e) => setBand('surface', (e.currentTarget as HTMLSelectElement).value)}
			>
				<option value="dasar">Dasar (ikuti tema)</option>
				<option value="kartu">Kartu</option>
				<option value="aksen-lembut">Aksen lembut</option>
			</select>
		</div>
	</div>

	<!-- Bidang pratinjau interaktif -->
	<div
		class="band-field surface-{surface}"
		bind:this={fieldEl}
		style="aspect-ratio: {RATIO_ASPECT[ratio]}"
		role="application"
		aria-label="Bidang pratinjau Block Bebas — seret elemen untuk memindahkan, atau pakai stepper di bawah"
	>
		{#if elements.length === 0}
			<p class="band-empty">Bidang masih kosong.<br />Tambah elemen pertama dari tombol di bawah.</p>
		{/if}
		{#each elements as el, i (i)}
			<div
				class="band-el"
				class:selected={i === selIdx}
				class:is-hidden={el.hidden === true}
				style="left: {el.x}%; top: {el.y}%; width: {effWidth(el)}%; z-index: {i + 1}"
				role="button"
				tabindex="0"
				aria-label="Elemen {elementName(el)}{el.hidden ? ' (tersembunyi)' : ''}"
				onpointerdown={(e) => beginDrag(e, i, 'move')}
				onkeydown={(e) => {
					if (e.key === 'Enter' || e.key === ' ') {
						selected = i;
						e.preventDefault();
					}
				}}
			>
				{#if el.kind === 'teks'}
					<div
						class="el-teks size-{el.size ?? 'normal'} font-{el.font ?? 'body'} color-{el.color ?? 'teks'}"
						style="text-align: {el.align ?? 'tengah'}; font-weight: {el.bold ? 700 : 400}"
					>
						{el.text ?? ''}
					</div>
				{:else if el.kind === 'gambar'}
					<div class="el-gambar radius-{el.radius ?? 'tema'} border-{el.border ?? 'tidak'}">
						<AssetThumb assetId={el.assetId ?? ''} alt="Foto elemen bidang" />
					</div>
				{:else if el.kind === 'stiker'}
					<div class="el-stiker size-{el.size ?? 'sedang'}">
						<span class="stiker-glyph" aria-hidden="true"></span>
						<span class="stiker-name">{elementName(el).replace('Stiker — ', '')}</span>
					</div>
				{:else if el.kind === 'tombol'}
					<span class="el-tombol style-{el.style ?? 'penuh'}">{el.label ?? ''}</span>
				{:else if el.kind === 'pemisah'}
					<div class="el-pemisah style-{el.style ?? 'garis'}" aria-hidden="true">
						{#if el.style === 'ornamen'}<span class="pemisah-glyph"></span>{/if}
					</div>
				{/if}
				{#if i === selIdx && hasWidth(el)}
					<span
						class="resize-handle"
						role="presentation"
						onpointerdown={(e) => {
							e.stopPropagation();
							beginDrag(e, i, 'resize');
						}}
					></span>
				{/if}
			</div>
		{/each}
	</div>
	<p class="hint">
		Seret elemen untuk memindah (posisi tersimpan sebagai persen), tarik titik di tepi
		kanan elemen terpilih untuk lebarnya — atau atur presisi lewat stepper di bawah.
		Tampilan final selalu mengikuti pratinjau render sungguhan.
	</p>

	<!-- Tambah elemen -->
	<div class="add-elements">
		<span class="add-label">Tambah elemen ({elements.length} / {MAX_BAND_ELEMENTS}):</span>
		<div class="add-btns">
			<button class="btn btn-ghost btn-sm" type="button" onclick={() => addElement('teks')} disabled={full}>+ Teks</button>
			<button class="btn btn-ghost btn-sm" type="button" onclick={() => addElement('gambar')} disabled={full}>+ Gambar</button>
			<button class="btn btn-ghost btn-sm" type="button" onclick={() => addElement('stiker')} disabled={full}>+ Stiker</button>
			<button class="btn btn-ghost btn-sm" type="button" onclick={() => addElement('tombol')} disabled={full}>+ Tombol</button>
			<button class="btn btn-ghost btn-sm" type="button" onclick={() => addElement('pemisah')} disabled={full}>+ Pemisah</button>
		</div>
		{#if full}
			<p class="hint warn-text">Bidang penuh — maksimal {MAX_BAND_ELEMENTS} elemen per bidang. Hapus elemen untuk menambah lagi.</p>
		{/if}
	</div>

	<!-- Daftar elemen (urutan = tumpukan/layer) -->
	{#if elements.length > 0}
		<ul class="el-list">
			{#each elements as el, i (i)}
				<li class="el-row" class:selected={i === selIdx}>
					<button
						type="button"
						class="el-name"
						onclick={() => (selected = i)}
						aria-pressed={i === selIdx}
					>
						<span class="el-kind">{KIND_LABELS[el.kind]}</span>
						{elementName(el)}
						{#if el.hidden}<span class="chip chip-grey">Tersembunyi</span>{/if}
					</button>
					<span class="el-actions">
						<button type="button" class="mini-btn" title="Naikkan layer (tampil lebih di atas)" aria-label="Naikkan layer elemen {i + 1}" onclick={() => moveEl(i, 1)} disabled={i === elements.length - 1}>↑</button>
						<button type="button" class="mini-btn" title="Turunkan layer" aria-label="Turunkan layer elemen {i + 1}" onclick={() => moveEl(i, -1)} disabled={i === 0}>↓</button>
						<button type="button" class="mini-btn wide" onclick={() => patchEl(i, { hidden: el.hidden !== true })}>
							{el.hidden ? 'Tampilkan' : 'Sembunyikan'}
						</button>
						<button type="button" class="mini-btn wide" onclick={() => duplicateEl(i)} disabled={full}>Duplikat</button>
						<button type="button" class="mini-btn wide danger" onclick={() => removeEl(i)}>Hapus</button>
					</span>
				</li>
			{/each}
		</ul>
		<p class="hint">Urutan daftar = tumpukan: elemen terakhir tampil paling atas di bidang.</p>
	{/if}

	<!-- Properti elemen terpilih -->
	{#if sel}
		<div class="fb-props">
			<h3>Properti — {elementName(sel)}</h3>
			<div class="stepper-row">
				<Stepper
					label="Posisi X"
					value={sel.x}
					min={0}
					max={100 - effWidth(sel)}
					onSet={(v) => patchEl(selIdx, { x: v })}
				/>
				<Stepper
					label="Posisi Y"
					value={sel.y}
					min={0}
					max={BAND_MAX_Y}
					onSet={(v) => patchEl(selIdx, { y: v })}
				/>
				{#if hasWidth(sel)}
					<Stepper
						label="Lebar"
						value={sel.w ?? minWidth(sel)}
						min={minWidth(sel)}
						max={100 - sel.x}
						onSet={(v) => patchEl(selIdx, { w: v })}
					/>
				{/if}
			</div>

			{#if sel.kind === 'teks'}
				<div class="field">
					<label for="{uid}-text">Isi teks</label>
					<textarea
						id="{uid}-text"
						rows="2"
						maxlength="300"
						value={sel.text ?? ''}
						oninput={(e) => patchEl(selIdx, { text: (e.currentTarget as HTMLTextAreaElement).value })}
					></textarea>
				</div>
				<div class="prop-grid">
					<div class="field">
						<label for="{uid}-tsize">Ukuran teks</label>
						<select id="{uid}-tsize" value={sel.size ?? 'normal'} onchange={(e) => patchEl(selIdx, { size: (e.currentTarget as HTMLSelectElement).value })}>
							{#each TEKS_SIZE_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
					<div class="field">
						<label for="{uid}-tfont">Huruf</label>
						<select id="{uid}-tfont" value={sel.font ?? 'body'} onchange={(e) => patchEl(selIdx, { font: (e.currentTarget as HTMLSelectElement).value })}>
							{#each TEKS_FONT_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
					<div class="field">
						<label for="{uid}-talign">Perataan</label>
						<select id="{uid}-talign" value={sel.align ?? 'tengah'} onchange={(e) => patchEl(selIdx, { align: (e.currentTarget as HTMLSelectElement).value })}>
							{#each TEKS_ALIGN_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
					<div class="field">
						<label for="{uid}-tcolor">Warna teks</label>
						<select id="{uid}-tcolor" value={sel.color ?? 'teks'} onchange={(e) => patchEl(selIdx, { color: (e.currentTarget as HTMLSelectElement).value })}>
							{#each colorOptions as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
				</div>
				<label class="check-row">
					<input
						type="checkbox"
						checked={sel.bold === true}
						onchange={(e) => patchEl(selIdx, { bold: (e.currentTarget as HTMLInputElement).checked })}
					/>
					<span>Tebal (bold)</span>
				</label>
			{:else if sel.kind === 'gambar'}
				<div class="gambar-row">
					<span class="gambar-thumb"><AssetThumb assetId={sel.assetId ?? ''} /></span>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => (pickerFor = 'replace')}>
						Ganti foto
					</button>
					<span class="small muted">{(sel.assetId ?? '').slice(0, 13)}…</span>
				</div>
				<div class="prop-grid">
					<div class="field">
						<label for="{uid}-gradius">Sudut foto</label>
						<select id="{uid}-gradius" value={sel.radius ?? 'tema'} onchange={(e) => patchEl(selIdx, { radius: (e.currentTarget as HTMLSelectElement).value })}>
							{#each GAMBAR_RADIUS_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
					<div class="field">
						<label for="{uid}-gborder">Bingkai</label>
						<select id="{uid}-gborder" value={sel.border ?? 'tidak'} onchange={(e) => patchEl(selIdx, { border: (e.currentTarget as HTMLSelectElement).value })}>
							{#each GAMBAR_BORDER_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
				</div>
			{:else if sel.kind === 'stiker'}
				<div class="field">
					<label for="{uid}-ssource">Sumber stiker</label>
					<select
						id="{uid}-ssource"
						value={sel.pose ? 'pose' : 'set'}
						onchange={(e) => setStikerSource(selIdx, (e.currentTarget as HTMLSelectElement).value as 'set' | 'pose')}
					>
						<option value="set">Set ornamen</option>
						<option value="pose">Pose karakter</option>
					</select>
				</div>
				<div class="prop-grid">
					{#if sel.pose}
						<div class="field">
							<label for="{uid}-spose">Pose karakter</label>
							<select id="{uid}-spose" value={sel.pose} onchange={(e) => patchEl(selIdx, { pose: (e.currentTarget as HTMLSelectElement).value })}>
								{#each POSE_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
							</select>
						</div>
					{:else}
						<div class="field">
							<label for="{uid}-sset">Set ornamen</label>
							<select id="{uid}-sset" value={sel.set ?? 'floral'} onchange={(e) => patchEl(selIdx, { set: (e.currentTarget as HTMLSelectElement).value })}>
								{#each STIKER_SETS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
							</select>
						</div>
					{/if}
					<div class="field">
						<label for="{uid}-ssize">Ukuran stiker</label>
						<select id="{uid}-ssize" value={sel.size ?? 'sedang'} onchange={(e) => patchEl(selIdx, { size: (e.currentTarget as HTMLSelectElement).value })}>
							{#each STIKER_SIZE_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
						</select>
					</div>
				</div>
				<p class="hint">Stiker tidak memakai Lebar — ukurannya dari pilihan Kecil/Sedang/Besar.</p>
			{:else if sel.kind === 'tombol'}
				<div class="field">
					<label for="{uid}-blabel">Label tombol</label>
					<input
						id="{uid}-blabel"
						type="text"
						maxlength="40"
						value={sel.label ?? ''}
						oninput={(e) => patchEl(selIdx, { label: (e.currentTarget as HTMLInputElement).value })}
					/>
				</div>
				<div class="field">
					<label for="{uid}-burl">Tautan tombol (https)</label>
					<input
						id="{uid}-burl"
						type="url"
						maxlength="500"
						placeholder="https://…"
						value={sel.url ?? ''}
						oninput={(e) => patchEl(selIdx, { url: (e.currentTarget as HTMLInputElement).value })}
					/>
					<p class="hint">Hanya tautan https:// yang diterima server.</p>
				</div>
				<div class="field">
					<label for="{uid}-bstyle">Gaya tombol</label>
					<select id="{uid}-bstyle" value={sel.style ?? 'penuh'} onchange={(e) => patchEl(selIdx, { style: (e.currentTarget as HTMLSelectElement).value })}>
						{#each TOMBOL_STYLE_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
					</select>
				</div>
			{:else if sel.kind === 'pemisah'}
				<div class="field">
					<label for="{uid}-pstyle">Gaya pemisah</label>
					<select id="{uid}-pstyle" value={sel.style ?? 'garis'} onchange={(e) => patchEl(selIdx, { style: (e.currentTarget as HTMLSelectElement).value })}>
						{#each PEMISAH_STYLE_OPTIONS as opt (opt.value)}<option value={opt.value}>{opt.label}</option>{/each}
					</select>
				</div>
			{/if}
		</div>
	{/if}
</div>

{#if pickerFor}
	<MediaPicker
		{invitationId}
		kind="image"
		mode="single"
		selected={pickerFor === 'replace' && sel?.kind === 'gambar' && sel.assetId ? [sel.assetId] : []}
		quota={galleryQuota}
		{sectionAssetIds}
		onPick={onPickGambar}
		onClose={() => (pickerFor = null)}
	/>
{/if}

<style>
	.free-band {
		margin-top: 0.8rem;
	}
	.band-settings {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
		gap: 0.8rem;
		margin-bottom: 0.8rem;
	}
	.free-band .field {
		margin-bottom: 0.9rem;
	}
	.band-settings .field {
		margin-bottom: 0;
	}
	.free-band select,
	.free-band textarea,
	.free-band input[type='text'],
	.free-band input[type='url'] {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.free-band textarea {
		resize: vertical;
		min-height: 0;
	}
	.band-field {
		position: relative;
		width: 100%;
		border: 1.5px dashed var(--border);
		border-radius: 12px;
		overflow: hidden;
		background: var(--surface);
	}
	.band-field.surface-kartu {
		background: #fff;
		box-shadow: inset 0 0 0 6px var(--krem-soft);
	}
	.band-field.surface-aksen-lembut {
		background: var(--pinus-soft);
	}
	.band-empty {
		position: absolute;
		inset: 0;
		display: flex;
		align-items: center;
		justify-content: center;
		text-align: center;
		color: var(--ink-faint);
		font-size: 0.9rem;
		margin: 0;
		padding: 1rem;
	}
	.band-el {
		position: absolute;
		cursor: grab;
		touch-action: none;
		user-select: none;
		-webkit-user-select: none;
		border-radius: 6px;
	}
	.band-el > *:not(.resize-handle) {
		pointer-events: none;
	}
	.band-el.selected {
		outline: 2px solid var(--pinus);
		outline-offset: 1px;
	}
	.band-el.is-hidden {
		opacity: 0.45;
	}
	.band-el:active {
		cursor: grabbing;
	}
	.resize-handle {
		position: absolute;
		right: -11px;
		top: 50%;
		transform: translateY(-50%);
		width: 22px;
		height: 22px;
		border-radius: 50%;
		background: var(--pinus);
		border: 2px solid #fff;
		box-shadow: 0 1px 4px rgba(38, 34, 28, 0.35);
		cursor: ew-resize;
		touch-action: none;
		z-index: 5;
	}
	.el-teks {
		width: 100%;
		word-break: break-word;
		line-height: 1.35;
		padding: 0.15rem 0.25rem;
	}
	.el-teks.size-kecil {
		font-size: 0.8rem;
	}
	.el-teks.size-normal {
		font-size: 1rem;
	}
	.el-teks.size-besar {
		font-size: 1.35rem;
	}
	.el-teks.size-raksasa {
		font-size: 1.9rem;
	}
	.el-teks.font-display {
		font-family: var(--font-display);
	}
	.el-teks.font-body {
		font-family: var(--font-ui);
	}
	.el-teks.font-script {
		font-family: 'Segoe Script', 'Bradley Hand', cursive;
	}
	.el-teks.color-teks {
		color: var(--ink);
	}
	.el-teks.color-aksen {
		color: var(--emas-dark);
	}
	.el-teks.color-muted {
		color: var(--ink-muted);
	}
	.el-teks.color-sogan {
		color: var(--sogan);
	}
	.el-teks.color-redup {
		color: var(--ink-faint);
	}
	.el-gambar {
		width: 100%;
		aspect-ratio: 4 / 3;
		overflow: hidden;
		background: var(--krem-soft);
	}
	.el-gambar.radius-sharp {
		border-radius: 0;
	}
	.el-gambar.radius-round,
	.el-gambar.radius-tema {
		border-radius: 12px;
	}
	.el-gambar.radius-lingkaran {
		border-radius: 50%;
	}
	.el-gambar.border-aksen {
		border: 2px solid var(--emas);
	}
	.el-stiker {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 0.25rem;
		padding: 0.4rem 0.2rem;
		border: 1.5px dashed var(--emas);
		border-radius: 10px;
		background: rgba(255, 253, 248, 0.75);
		text-align: center;
	}
	.stiker-glyph {
		width: 16px;
		height: 16px;
		background: var(--emas);
		transform: rotate(45deg);
		border-radius: 3px;
		flex: none;
	}
	.el-stiker.size-kecil .stiker-glyph {
		width: 11px;
		height: 11px;
	}
	.el-stiker.size-besar .stiker-glyph {
		width: 22px;
		height: 22px;
	}
	.stiker-name {
		font-size: 0.72rem;
		font-weight: 600;
		color: var(--sogan);
		line-height: 1.2;
	}
	.el-tombol {
		display: flex;
		align-items: center;
		justify-content: center;
		min-height: 44px;
		padding: 0.55rem 0.8rem;
		border-radius: var(--radius-chip);
		font-weight: 700;
		font-size: 0.92rem;
		text-align: center;
	}
	.el-tombol.style-penuh {
		background: var(--pinus);
		color: #fff;
	}
	.el-tombol.style-garis {
		border: 2px solid var(--pinus);
		color: var(--pinus);
		background: transparent;
	}
	.el-pemisah {
		height: 14px;
		display: flex;
		align-items: center;
		justify-content: center;
	}
	.el-pemisah.style-garis {
		border-top: 2px solid var(--emas);
		height: 0;
		margin-top: 7px;
	}
	.el-pemisah.style-titik {
		border-top: 3px dotted var(--emas-dark);
		height: 0;
		margin-top: 6px;
	}
	.el-pemisah.style-ornamen {
		border-top: 1.5px solid var(--emas);
		height: 0;
		margin-top: 7px;
		position: relative;
	}
	.pemisah-glyph {
		position: absolute;
		top: -6px;
		left: 50%;
		width: 10px;
		height: 10px;
		background: var(--emas);
		transform: translateX(-50%) rotate(45deg);
		border-radius: 2px;
	}
	.add-elements {
		margin-top: 1rem;
	}
	.add-label {
		font-weight: 600;
		font-size: 0.92rem;
	}
	.add-btns {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		margin-top: 0.45rem;
	}
	.warn-text {
		color: var(--warn);
		font-weight: 600;
	}
	.el-list {
		list-style: none;
		margin: 1rem 0 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
	}
	.el-row {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		flex-wrap: wrap;
		border: 1px solid var(--border);
		border-radius: 10px;
		padding: 0.45rem 0.6rem;
		background: var(--surface);
	}
	.el-row.selected {
		border-color: var(--pinus);
		box-shadow: 0 0 0 1.5px var(--pinus);
	}
	.el-name {
		flex: 1 1 180px;
		text-align: left;
		background: none;
		border: none;
		font: inherit;
		font-weight: 600;
		cursor: pointer;
		padding: 0.35rem 0.2rem;
		display: flex;
		align-items: center;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
	.el-kind {
		font-size: 0.72rem;
		font-weight: 700;
		text-transform: uppercase;
		letter-spacing: 0.04em;
		color: var(--emas-dark);
	}
	.el-actions {
		display: flex;
		gap: 0.35rem;
		flex-wrap: wrap;
	}
	.mini-btn {
		min-height: 36px;
		min-width: 36px;
		padding: 0.3rem 0.55rem;
		border: 1.5px solid var(--border);
		border-radius: 8px;
		background: #fff;
		font: inherit;
		font-size: 0.85rem;
		font-weight: 600;
		cursor: pointer;
	}
	.mini-btn:disabled {
		opacity: 0.4;
		cursor: default;
	}
	.mini-btn.danger {
		color: var(--danger);
		border-color: var(--danger);
	}
	.fb-props {
		margin-top: 1.1rem;
		border-top: 1px solid var(--border);
		padding-top: 0.9rem;
	}
	.fb-props h3 {
		margin: 0 0 0.8rem;
		font-size: 1rem;
	}
	.stepper-row {
		display: flex;
		gap: 0.9rem;
		flex-wrap: wrap;
		margin-bottom: 0.9rem;
	}
	.prop-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
		gap: 0 0.9rem;
	}
	.check-row {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-height: 44px;
		font-weight: 600;
		cursor: pointer;
	}
	.check-row input[type='checkbox'] {
		width: 22px;
		height: 22px;
		accent-color: var(--pinus);
	}
	.gambar-row {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		flex-wrap: wrap;
		margin-bottom: 0.9rem;
	}
	.gambar-thumb {
		width: 72px;
		height: 72px;
		border: 1px solid var(--border);
		border-radius: 10px;
		overflow: hidden;
		flex: none;
		display: inline-block;
	}
</style>
