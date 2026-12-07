<!-- Pemilih aset media: tampilkan pustaka perangkat ini, unggah baru, pilih.
     mode single -> pilih 1 aset (kembalikan id); mode multi -> centang banyak.
     Kuota dicek sebelum reservasi (hitungan perangkat ini + section); server
     tetap menegakkan kuota final dan pesannya ditampilkan apa adanya. -->
<script lang="ts">
	import { api, ApiError } from '../api';
	import {
		ACCEPT_ATTR,
		countQuotaUsage,
		formatBytes,
		kindOf,
		loadLibrary,
		saveLibrary,
		uploadMedia,
		validateFile,
		type LibraryAsset,
		type MediaKind
	} from '../media';
	import AssetThumb from './AssetThumb.svelte';

	interface Props {
		invitationId: string;
		kind: MediaKind; // 'image' | 'video'
		mode: 'single' | 'multi';
		selected: string[]; // asset id yang sudah dipilih (di luar picker)
		quota: number | null; // null = tanpa batas
		sectionAssetIds: string[];
		onPick: (ids: string[]) => void;
		onClose: () => void;
	}
	let { invitationId, kind, mode, selected, quota, sectionAssetIds, onPick, onClose }: Props =
		$props();

	let library = $state<LibraryAsset[]>([]);
	let picked = $state<string[]>([]);
	let initialized = $state(false);
	// Nilai awal dari props — diisi sebelum render pertama (bukan di
	// initializer $state agar tidak menangkap nilai awal secara statis).
	$effect.pre(() => {
		if (!initialized) {
			library = loadLibrary(invitationId);
			picked = [...selected];
			initialized = true;
		}
	});
	let error = $state('');
	let busy = $state(false);
	let progress = $state('');
	let fileInput: HTMLInputElement | null = $state(null);

	const kindLabel = $derived(kind === 'image' ? 'foto' : 'video');
	const usage = $derived(countQuotaUsage(library, sectionAssetIds));
	const used = $derived(kind === 'image' ? usage.images : usage.videos);
	const quotaText = $derived(
		quota === null ? 'tanpa batas' : `${used} dari ${quota} terpakai`
	);

	function toggle(id: string) {
		if (mode === 'single') {
			picked = picked[0] === id ? [] : [id];
		} else if (picked.includes(id)) {
			picked = picked.filter((x) => x !== id);
		} else {
			picked = [...picked, id];
		}
	}

	async function onFile(e: Event) {
		const input = e.target as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		error = '';
		const vErr = validateFile(file);
		if (vErr) {
			error = vErr;
			return;
		}
		if (kindOf(file.type) !== kind) {
			error = `Berkas ini ${kindOf(file.type) === 'image' ? 'foto' : kindOf(file.type) === 'video' ? 'video' : 'audio'} — pemilih ini hanya menerima ${kindLabel}.`;
			return;
		}
		if (quota !== null && used >= quota) {
			error = `Kuota ${kindLabel} paket tercapai (${quota}). Hapus aset lama atau upgrade paket.`;
			return;
		}
		busy = true;
		progress = 'Mereservasi…';
		try {
			const out = await uploadMedia(invitationId, file, (p) => {
				progress =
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
				kind: kindOf(out.content_type),
				created_at: new Date().toISOString()
			};
			library = [asset, ...library];
			saveLibrary(invitationId, library);
			picked = mode === 'single' ? [asset.asset_id] : [...picked, asset.asset_id];
			progress = '';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Unggah gagal. Coba lagi.';
			progress = '';
		} finally {
			busy = false;
		}
	}

	function confirm() {
		onPick(picked);
		onClose();
	}
</script>

<div class="picker-backdrop" role="dialog" aria-modal="true" aria-label="Pilih {kindLabel}">
	<div class="picker">
		<div class="picker-head">
			<h3>Pilih {kindLabel}</h3>
			<button class="btn btn-ghost btn-sm" type="button" onclick={onClose}>Tutup</button>
		</div>
		<p class="small muted">
			Kuota {kindLabel} paket: {quotaText}. Hitungan dari perangkat ini + aset yang dirujuk
			section — kuota final ditegakkan server saat unggah.
		</p>

		{#if error}
			<div class="alert alert-error" role="alert">{error}</div>
		{/if}

		<div class="upload-row">
			<input
				type="file"
				accept={ACCEPT_ATTR}
				bind:this={fileInput}
				onchange={onFile}
				disabled={busy}
				aria-label="Unggah {kindLabel} baru"
			/>
			{#if busy}<span class="small muted" role="status">{progress}</span>{/if}
		</div>

		{#if library.filter((a) => a.kind === kind).length === 0}
			<p class="empty-note">Belum ada {kindLabel} di pustaka perangkat ini. Unggah satu di atas.</p>
		{:else}
			<div class="asset-grid">
				{#each library.filter((a) => a.kind === kind) as a (a.asset_id)}
					<button
						type="button"
						class="asset-cell"
						class:picked={picked.includes(a.asset_id)}
						onclick={() => toggle(a.asset_id)}
						aria-pressed={picked.includes(a.asset_id)}
					>
						<span class="thumb"><AssetThumb assetId={a.asset_id} storageKey={a.storage_key} contentType={a.content_type} /></span>
						<span class="asset-meta">{formatBytes(a.size_bytes)}</span>
						{#if picked.includes(a.asset_id)}<span class="asset-check" aria-hidden="true">✓</span>{/if}
					</button>
				{/each}
			</div>
		{/if}

		{#if sectionAssetIds.length > 0}
			<p class="small muted">
				Aset lain yang dirujuk section undangan ini (diunggah dari perangkat lain):
				{sectionAssetIds.length} aset — pilih lewat daftar ini bila diperlukan.
			</p>
			<div class="asset-grid">
				{#each sectionAssetIds.filter((id) => !library.some((a) => a.asset_id === id)) as id (id)}
					<button
						type="button"
						class="asset-cell"
						class:picked={picked.includes(id)}
						onclick={() => toggle(id)}
						aria-pressed={picked.includes(id)}
					>
						<span class="thumb"><AssetThumb assetId={id} /></span>
						<span class="asset-meta">{id.slice(0, 8)}…</span>
						{#if picked.includes(id)}<span class="asset-check" aria-hidden="true">✓</span>{/if}
					</button>
				{/each}
			</div>
		{/if}

		<div class="picker-foot">
			<button class="btn btn-primary" type="button" onclick={confirm} disabled={mode === 'single' && picked.length === 0}>
				Pakai {picked.length > 0 ? `(${picked.length})` : ''}
			</button>
		</div>
	</div>
</div>

<style>
	.picker-backdrop {
		position: fixed;
		inset: 0;
		background: rgba(38, 34, 28, 0.55);
		display: flex;
		align-items: flex-end;
		justify-content: center;
		z-index: 50;
	}
	.picker {
		background: var(--surface);
		border-radius: 20px 20px 0 0;
		width: 100%;
		max-width: 720px;
		max-height: 88svh;
		overflow-y: auto;
		padding: 1.2rem 1.2rem 1.5rem;
	}
	@media (min-width: 720px) {
		.picker-backdrop {
			align-items: center;
			padding: 1rem;
		}
		.picker {
			border-radius: var(--radius-card);
		}
	}
	.picker-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
	}
	.picker-head h3 {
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
	.asset-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
		gap: 0.75rem;
	}
	.asset-cell {
		position: relative;
		border: 2px solid var(--border);
		border-radius: 12px;
		overflow: hidden;
		background: var(--surface);
		padding: 0;
		text-align: left;
	}
	.asset-cell.picked {
		border-color: var(--pinus);
		box-shadow: 0 0 0 2px var(--pinus);
	}
	.asset-cell .thumb {
		display: block;
		aspect-ratio: 1;
		overflow: hidden;
	}
	.asset-meta {
		display: block;
		font-size: 0.78rem;
		color: var(--ink-muted);
		padding: 0.3rem 0.5rem;
	}
	.asset-check {
		position: absolute;
		top: 0.35rem;
		right: 0.35rem;
		width: 26px;
		height: 26px;
		border-radius: 50%;
		background: var(--pinus);
		color: #fff;
		display: flex;
		align-items: center;
		justify-content: center;
		font-weight: 800;
	}
	.picker-foot {
		margin-top: 1.1rem;
		display: flex;
		justify-content: flex-end;
	}
</style>
