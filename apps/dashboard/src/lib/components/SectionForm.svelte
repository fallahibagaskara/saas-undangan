<!-- Form konfigurasi satu section — field dirender dari katalog
     (lib/sections.ts). Perubahan diteruskan ke induk lewat onChange(config);
     penyimpanan ke server dilakukan tombol Simpan di induk (bukan autosave). -->
<script lang="ts">
	import type { FieldSpec, SectionTypeDef } from '../sections';
	import { EVENT_KINDS } from '../sections';
	import MediaPicker from './MediaPicker.svelte';
	import AssetThumb from './AssetThumb.svelte';
	import type { MediaKind } from '../media';

	interface Props {
		def: SectionTypeDef;
		config: Record<string, unknown>;
		invitationId: string;
		galleryQuota: number | null;
		videoQuota: number | null;
		sectionAssetIds: string[];
		onChange: (config: Record<string, unknown>) => void;
	}
	let { def, config, invitationId, galleryQuota, videoQuota, sectionAssetIds, onChange }: Props =
		$props();

	let picker: { field: FieldSpec; mode: 'single' | 'multi' } | null = $state(null);

	function set(key: string, value: unknown) {
		const next = { ...config, [key]: value };
		onChange(next);
	}

	function getStr(key: string): string {
		const v = config[key];
		return typeof v === 'string' ? v : '';
	}
	// Select: nilai tampil selalu string; field numeric (skema integer,
	// cth. gallery.columns) membaca angka tersimpan sebagai stringnya.
	function getSelect(field: FieldSpec): string {
		const v = config[field.key];
		if (typeof v === 'string') return v;
		if (field.numeric && typeof v === 'number') return String(v);
		return '';
	}
	// Pilihan kosong ("— pilih —") = bawaan: kunci DIHAPUS dari config
	// (pola yang sama dengan DisplayForm — renderer memakai nilai
	// bawaannya). Field numeric menulis Number, bukan string, agar lolos
	// skema integer di server.
	function setSelect(field: FieldSpec, raw: string) {
		if (raw === '') {
			const next = { ...config };
			delete next[field.key];
			onChange(next);
			return;
		}
		set(field.key, field.numeric ? Number(raw) : raw);
	}
	function getNum(key: string): number | '' {
		const v = config[key];
		return typeof v === 'number' ? v : '';
	}
	function getBool(key: string): boolean {
		return config[key] === true;
	}
	function getArr(key: string): unknown[] {
		const v = config[key];
		return Array.isArray(v) ? v : [];
	}

	// --- story entries ---
	function storyEntries(): { year?: string; title: string; text: string }[] {
		return getArr('entries') as { year?: string; title: string; text: string }[];
	}
	function setStory(i: number, patch: Partial<{ year: string; title: string; text: string }>) {
		const list = [...storyEntries()];
		list[i] = { ...list[i], ...patch };
		set('entries', list);
	}
	function addStory() {
		if (storyEntries().length >= 20) return;
		set('entries', [...storyEntries(), { year: '', title: '', text: '' }]);
	}
	function removeStory(i: number) {
		set(
			'entries',
			storyEntries().filter((_, j) => j !== i)
		);
	}
	function moveStory(i: number, dir: -1 | 1) {
		const list = [...storyEntries()];
		const j = i + dir;
		if (j < 0 || j >= list.length) return;
		[list[i], list[j]] = [list[j], list[i]];
		set('entries', list);
	}

	// --- mixed-gallery items ---
	type MixedItem = { kind: 'foto' | 'video'; assetId: string; caption?: string };
	function mixedItems(): MixedItem[] {
		return getArr('items') as MixedItem[];
	}
	function setMixed(i: number, patch: Partial<MixedItem>) {
		const list = [...mixedItems()];
		list[i] = { ...list[i], ...patch };
		set('items', list);
	}
	function addMixed(kind: 'foto' | 'video') {
		if (mixedItems().length >= 24) return;
		set('items', [...mixedItems(), { kind, assetId: '', caption: '' }]);
	}
	function removeMixed(i: number) {
		set(
			'items',
			mixedItems().filter((_, j) => j !== i)
		);
	}

	function openPicker(field: FieldSpec) {
		picker = { field, mode: field.kind === 'asset-multi' ? 'multi' : 'single' };
	}
	function onPick(ids: string[]) {
		if (!picker) return;
		const { field, mode } = picker;
		if (mode === 'single') set(field.key, ids[0] ?? '');
		else set(field.key, ids);
		picker = null;
	}
</script>

<div class="sec-form">
	{#each def.fields as field (field.key)}
		<div class="field">
			<label for="f-{def.type}-{field.key}">
				{field.label}{#if field.required} <span class="req" aria-label="wajib diisi">*</span>{/if}
			</label>

			{#if field.kind === 'text'}
				<input
					id="f-{def.type}-{field.key}"
					type="text"
					value={getStr(field.key)}
					maxlength={field.maxLength}
					placeholder={field.placeholder ?? ''}
					oninput={(e) => set(field.key, (e.target as HTMLInputElement).value)}
				/>
			{:else if field.kind === 'textarea'}
				<textarea
					id="f-{def.type}-{field.key}"
					rows="3"
					value={getStr(field.key)}
					maxlength={field.maxLength}
					placeholder={field.placeholder ?? ''}
					oninput={(e) => set(field.key, (e.target as HTMLTextAreaElement).value)}
				></textarea>
			{:else if field.kind === 'number'}
				<input
					id="f-{def.type}-{field.key}"
					type="number"
					value={getNum(field.key)}
					min={field.min}
					max={field.max}
					oninput={(e) => {
						const v = (e.target as HTMLInputElement).value;
						set(field.key, v === '' ? undefined : Number(v));
					}}
				/>
			{:else if field.kind === 'date'}
				<input
					id="f-{def.type}-{field.key}"
					type="date"
					value={getStr(field.key)}
					oninput={(e) => set(field.key, (e.target as HTMLInputElement).value)}
				/>
			{:else if field.kind === 'checkbox'}
				<label class="check-row" for="f-{def.type}-{field.key}">
					<input
						id="f-{def.type}-{field.key}"
						type="checkbox"
						checked={getBool(field.key)}
						onchange={(e) => set(field.key, (e.target as HTMLInputElement).checked)}
					/>
					<span>{field.label}</span>
				</label>
			{:else if field.kind === 'select'}
				<select
					id="f-{def.type}-{field.key}"
					value={getSelect(field)}
					onchange={(e) => setSelect(field, (e.target as HTMLSelectElement).value)}
				>
					<option value="">— pilih —</option>
					{#each field.options ?? [] as opt (opt.value)}
						<option value={opt.value}>{opt.label}</option>
					{/each}
				</select>
			{:else if field.kind === 'asset'}
				<div class="asset-row">
					{#if getStr(field.key)}
						<span class="asset-thumb"><AssetThumb assetId={getStr(field.key)} /></span>
						<span class="small muted">{getStr(field.key).slice(0, 13)}…</span>
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => set(field.key, '')}>
							Hapus
						</button>
					{/if}
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => openPicker(field)}>
						{getStr(field.key) ? 'Ganti' : 'Pilih'} {field.assetKind === 'video' ? 'video' : 'foto'}
					</button>
				</div>
			{:else if field.kind === 'asset-multi'}
				<div class="asset-multi">
					{#each getArr(field.key) as id, i (id)}
						<span class="asset-thumb">
							<AssetThumb assetId={String(id)} />
							<button
								class="asset-remove"
								type="button"
								aria-label="Hapus foto {i + 1}"
								onclick={() =>
									set(
										field.key,
										getArr(field.key).filter((_, j) => j !== i)
									)}>×</button
							>
						</span>
					{/each}
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => openPicker(field)}>
						+ Tambah foto ({getArr(field.key).length}{galleryQuota === null ? '' : ` / ${galleryQuota}`})
					</button>
				</div>
			{:else if field.kind === 'event-kinds'}
				<div class="check-list">
					{#each EVENT_KINDS as k (k.value)}
						<label class="check-row">
							<input
								type="checkbox"
								checked={(getArr(field.key) as string[]).includes(k.value)}
								onchange={(e) => {
									const cur = getArr(field.key) as string[];
									const on = (e.target as HTMLInputElement).checked;
									set(
										field.key,
										on ? [...cur, k.value] : cur.filter((x) => x !== k.value)
									);
								}}
							/>
							<span>{k.label}</span>
						</label>
					{/each}
				</div>
			{:else if field.kind === 'story-entries'}
				<div class="entries">
					{#each storyEntries() as entry, i (i)}
						<fieldset class="entry">
							<legend>Entri {i + 1}</legend>
							<div class="field">
								<label for="st-{i}-year">Tahun</label>
								<input
									id="st-{i}-year"
									type="text"
									value={entry.year ?? ''}
									maxlength={20}
									placeholder="cth. 2020"
									oninput={(e) => setStory(i, { year: (e.target as HTMLInputElement).value })}
								/>
							</div>
							<div class="field">
								<label for="st-{i}-title">Judul</label>
								<input
									id="st-{i}-title"
									type="text"
									value={entry.title}
									maxlength={120}
									oninput={(e) => setStory(i, { title: (e.target as HTMLInputElement).value })}
								/>
							</div>
							<div class="field">
								<label for="st-{i}-text">Cerita</label>
								<textarea
									id="st-{i}-text"
									rows="2"
									value={entry.text}
									maxlength={1000}
									oninput={(e) => setStory(i, { text: (e.target as HTMLTextAreaElement).value })}
								></textarea>
							</div>
							<div class="entry-actions">
								<button class="btn btn-ghost btn-sm" type="button" onclick={() => moveStory(i, -1)} disabled={i === 0}>↑ Naik</button>
								<button class="btn btn-ghost btn-sm" type="button" onclick={() => moveStory(i, 1)} disabled={i === storyEntries().length - 1}>↓ Turun</button>
								<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => removeStory(i)}>Hapus</button>
							</div>
						</fieldset>
					{/each}
					<button class="btn btn-ghost btn-sm" type="button" onclick={addStory} disabled={storyEntries().length >= 20}>
						+ Tambah entri ({storyEntries().length} / 20)
					</button>
				</div>
			{:else if field.kind === 'mixed-items'}
				<div class="entries">
					{#each mixedItems() as item, i (i)}
						<fieldset class="entry">
							<legend>Item {i + 1} · {item.kind === 'video' ? 'Video' : 'Foto'}</legend>
							{#if item.assetId}
								<span class="asset-thumb"><AssetThumb assetId={item.assetId} /></span>
								<span class="small muted">{item.assetId.slice(0, 13)}…</span>
							{/if}
							<div class="entry-actions">
								<button class="btn btn-ghost btn-sm" type="button" onclick={() => {
									picker = { field: { key: `__mixed_${i}`, label: '', kind: 'asset', assetKind: item.kind === 'video' ? 'video' : 'image' }, mode: 'single' };
								}}>
									{item.assetId ? 'Ganti aset' : 'Pilih aset'}
								</button>
								<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => removeMixed(i)}>Hapus</button>
							</div>
							<div class="field">
								<label for="mx-{i}-cap">Keterangan</label>
								<input
									id="mx-{i}-cap"
									type="text"
									value={item.caption ?? ''}
									maxlength={160}
									oninput={(e) => setMixed(i, { caption: (e.target as HTMLInputElement).value })}
								/>
							</div>
						</fieldset>
					{/each}
					<div class="entry-actions">
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => addMixed('foto')} disabled={mixedItems().length >= 24}>+ Foto</button>
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => addMixed('video')} disabled={mixedItems().length >= 24}>+ Video</button>
						<span class="small muted">{mixedItems().length} / 24 item</span>
					</div>
				</div>
			{/if}

			{#if field.hint}<p class="hint">{field.hint}</p>{/if}
		</div>
	{/each}
</div>

{#if picker}
	<MediaPicker
		{invitationId}
		kind={picker.field.assetKind ?? 'image'}
		mode={picker.mode}
		selected={picker.field.key.startsWith('__mixed_')
			? mixedItems()[Number(picker.field.key.slice(8))]?.assetId
				? [mixedItems()[Number(picker.field.key.slice(8))].assetId]
				: []
			: picker.mode === 'single'
				? getStr(picker.field.key)
					? [getStr(picker.field.key)]
					: []
				: (getArr(picker.field.key) as string[])}
		quota={picker.field.assetKind === 'video' ? videoQuota : galleryQuota}
		{sectionAssetIds}
		onPick={(ids) => {
			if (picker && picker.field.key.startsWith('__mixed_')) {
				setMixed(Number(picker.field.key.slice(8)), { assetId: ids[0] ?? '' });
				picker = null;
			} else {
				onPick(ids);
			}
		}}
		onClose={() => (picker = null)}
	/>
{/if}

<style>
	.sec-form .field {
		margin-bottom: 0.9rem;
	}
	.req {
		color: var(--danger);
	}
	.sec-form select,
	.sec-form textarea {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.sec-form textarea {
		resize: vertical;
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
	.check-list {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1.2rem;
	}
	.asset-row {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		flex-wrap: wrap;
	}
	.asset-thumb {
		position: relative;
		display: inline-block;
		width: 72px;
		height: 72px;
		border: 1px solid var(--border);
		border-radius: 10px;
		overflow: hidden;
		flex: none;
	}
	.asset-multi {
		display: flex;
		flex-wrap: wrap;
		gap: 0.6rem;
		align-items: center;
	}
	.asset-remove {
		position: absolute;
		top: 2px;
		right: 2px;
		width: 24px;
		height: 24px;
		border-radius: 50%;
		border: none;
		background: rgba(38, 34, 28, 0.75);
		color: #fff;
		font-size: 1rem;
		line-height: 1;
		cursor: pointer;
	}
	.entries {
		display: flex;
		flex-direction: column;
		gap: 0.8rem;
	}
	.entry {
		border: 1px solid var(--border);
		border-radius: 12px;
		padding: 0.8rem;
		margin: 0;
	}
	.entry legend {
		font-weight: 700;
		font-size: 0.9rem;
		color: var(--pinus);
		padding: 0 0.4rem;
	}
	.entry-actions {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
		align-items: center;
		margin-top: 0.4rem;
	}
</style>
