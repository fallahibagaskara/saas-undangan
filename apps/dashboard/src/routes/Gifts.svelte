<!-- Hadiah — rekening amplop digital (E-Angpao) dari data undangan yang
     sebenarnya + Gift Registry fungsional (endpoint /gift-registry):
     mempelai mengelola daftar keinginan; tamu melihatnya di halaman publik
     dan menandai "akan dibeli" (nama pengklaim hanya terlihat di sini).
     Ubah rekening dilakukan di tab Data editor (dengan peringatan re-auth
     sesuai aturan keamanan Rizky); halaman ini hanya menampilkan. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from '../lib/router';
	import { api, ApiError } from '../lib/api';
	import { formatIDR, formatDateTime } from '../lib/format';
	import type { GiftRegistryItemDTO, InvitationAccount, InvitationDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let invitations = $state<InvitationDTO[]>([]);
	let selectedId = $state('');
	let accounts = $state<InvitationAccount[]>([]);
	let loadingAccounts = $state(false);
	let copied = $state('');

	let registry = $state<GiftRegistryItemDTO[]>([]);
	let loadingRegistry = $state(false);
	let registryError = $state('');
	let rName = $state('');
	let rPrice = $state('');
	let rStoreURL = $state('');
	let rNote = $state('');
	let rSaving = $state(false);
	let editingId = $state('');
	let eName = $state('');
	let ePrice = $state('');
	let eStoreURL = $state('');
	let eNote = $state('');
	let eSaving = $state(false);

	onMount(async () => {
		try {
			const inv = await api.listInvitations();
			invitations = inv.items ?? [];
			if (invitations.length > 0) {
				selectedId = invitations[0].id;
				await loadAccounts();
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat undangan.';
		} finally {
			loading = false;
		}
	});

	async function loadAccounts() {
		if (!selectedId) return;
		loadingAccounts = true;
		try {
			const d = await api.getInvitationData(selectedId);
			accounts = d?.accounts ?? [];
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat rekening amplop.';
			accounts = [];
		} finally {
			loadingAccounts = false;
		}
		await loadRegistry();
	}

	async function loadRegistry() {
		if (!selectedId) return;
		loadingRegistry = true;
		registryError = '';
		try {
			const d = await api.listGiftRegistry(selectedId);
			registry = d.items ?? [];
		} catch (err) {
			registryError = err instanceof ApiError ? err.message : 'Gagal memuat Gift Registry.';
			registry = [];
		} finally {
			loadingRegistry = false;
		}
	}

	function priceValue(raw: string): number | null {
		const n = Number(raw.replace(/[^0-9]/g, ''));
		return raw.trim() === '' || Number.isNaN(n) || n <= 0 ? null : n;
	}

	async function addRegistryItem(e: SubmitEvent) {
		e.preventDefault();
		if (!rName.trim() || !selectedId) return;
		rSaving = true;
		registryError = '';
		try {
			const item = await api.createGiftRegistryItem(selectedId, {
				name: rName.trim(),
				estimated_price: priceValue(rPrice),
				store_url: rStoreURL.trim() || undefined,
				note: rNote.trim() || undefined
			});
			registry = [...registry, item];
			rName = '';
			rPrice = '';
			rStoreURL = '';
			rNote = '';
		} catch (err) {
			registryError = err instanceof ApiError ? err.message : 'Gagal menambah barang.';
		} finally {
			rSaving = false;
		}
	}

	function startEdit(item: GiftRegistryItemDTO) {
		editingId = item.id;
		eName = item.name;
		ePrice = item.estimated_price ? String(item.estimated_price) : '';
		eStoreURL = item.store_url ?? '';
		eNote = item.note ?? '';
	}

	async function saveEdit(item: GiftRegistryItemDTO) {
		if (!eName.trim() || !selectedId) return;
		eSaving = true;
		registryError = '';
		try {
			const updated = await api.updateGiftRegistryItem(selectedId, item.id, {
				name: eName.trim(),
				estimated_price: priceValue(ePrice),
				store_url: eStoreURL.trim() || undefined,
				note: eNote.trim() || undefined
			});
			registry = registry.map((r) => (r.id === item.id ? updated : r));
			editingId = '';
		} catch (err) {
			registryError = err instanceof ApiError ? err.message : 'Gagal menyimpan perubahan.';
		} finally {
			eSaving = false;
		}
	}

	async function clearClaim(item: GiftRegistryItemDTO) {
		if (!selectedId) return;
		registryError = '';
		try {
			const updated = await api.updateGiftRegistryItem(selectedId, item.id, {
				name: item.name,
				estimated_price: item.estimated_price ?? null,
				store_url: item.store_url || undefined,
				note: item.note || undefined,
				clear_claim: true
			});
			registry = registry.map((r) => (r.id === item.id ? updated : r));
		} catch (err) {
			registryError = err instanceof ApiError ? err.message : 'Gagal melepas klaim.';
		}
	}

	async function removeItem(item: GiftRegistryItemDTO) {
		if (!selectedId) return;
		if (!confirm(`Hapus "${item.name}" dari Gift Registry?`)) return;
		registryError = '';
		try {
			await api.deleteGiftRegistryItem(selectedId, item.id);
			registry = registry.filter((r) => r.id !== item.id);
		} catch (err) {
			registryError = err instanceof ApiError ? err.message : 'Gagal menghapus barang.';
		}
	}

	async function copy(text: string, label: string) {
		try {
			await navigator.clipboard.writeText(text);
			copied = label;
			setTimeout(() => (copied = ''), 2000);
		} catch {
			copied = '';
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<h1>Hadiah</h1>
		<p>Amplop digital (E-Angpao) dan daftar hadiah (Gift Registry) untuk tamu.</p>
	</div>

	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="muted" role="status">Memuat…</p>
	{:else if invitations.length === 0}
		<section class="card">
			<h2>Belum ada undangan</h2>
			<p class="muted">Rekening amplop diatur per undangan. Buat undangan dulu lewat pesanan paket yang lunas.</p>
			<a class="btn btn-primary" href="/design" use:link>Ke halaman Design</a>
		</section>
	{:else}
		<div class="field">
			<label for="gift-inv">Undangan</label>
			<select
				id="gift-inv"
				bind:value={selectedId}
				onchange={loadAccounts}
			>
				{#each invitations as inv (inv.id)}
					<option value={inv.id}>{inv.title || inv.slug} ({inv.slug})</option>
				{/each}
			</select>
		</div>

		<section class="card" aria-label="Rekening amplop" style="margin-top: 1rem">
			<h2>Rekening Amplop ({accounts.length})</h2>
			{#if loadingAccounts}
				<p class="muted" role="status">Memuat rekening…</p>
			{:else if accounts.length === 0}
				<p class="empty-note">
					Belum ada rekening amplop di undangan ini. Isi di tab Data pada editor
					undangan — rekening tampil di undangan sebagai E-Angpao untuk tamu.
				</p>
			{:else}
				<ul class="account-list">
					{#each accounts as a, i (i)}
						<li>
							<div>
								<strong>{a.bank}</strong>
								<p class="small muted">a.n. {a.holder}</p>
								<p class="account-number"><code>{a.number}</code></p>
							</div>
							<button
								class="btn btn-ghost btn-sm"
								type="button"
								onclick={() => copy(a.number, `rek-${i}`)}
							>
								{copied === `rek-${i}` ? '✓ Tersalin' : 'Salin nomor'}
							</button>
						</li>
					{/each}
				</ul>
			{/if}
			<p class="small muted">
				Mengganti rekening amplop adalah tindakan sensitif — perubahan dilakukan
				dari editor (tab Data) dan akan meminta verifikasi ulang sebelum disimpan.
			</p>
			{#if selectedId}
				<a class="btn btn-ghost" href="/design/{selectedId}" use:link>Ubah di editor</a>
			{/if}
		</section>

		<section class="card" aria-label="Gift Registry" style="margin-top: 1rem">
			<h2>Gift Registry ({registry.length})</h2>
			<p class="small muted">
				Daftar barang yang kalian harapkan. Tamu melihat daftar ini di undangan
				yang diterbitkan dan bisa menandai “akan dibeli” — nama tamu yang
				memilih hanya terlihat oleh kalian di halaman ini.
			</p>
			{#if registryError}
				<div class="alert alert-error" role="alert">{registryError}</div>
			{/if}
			{#if loadingRegistry}
				<p class="muted" role="status">Memuat daftar hadiah…</p>
			{:else if registry.length === 0}
				<p class="empty-note">Belum ada barang di daftar. Tambahkan lewat formulir di bawah.</p>
			{:else}
				<ul class="account-list">
					{#each registry as item (item.id)}
						<li>
							{#if editingId === item.id}
								<form class="edit-form" onsubmit={(e) => { e.preventDefault(); saveEdit(item); }}>
									<div class="field">
										<label for="e-name-{item.id}">Nama barang</label>
										<input id="e-name-{item.id}" type="text" bind:value={eName} maxlength={120} required />
									</div>
									<div class="field">
										<label for="e-price-{item.id}">Harga perkiraan (Rp, opsional)</label>
										<input id="e-price-{item.id}" type="text" inputmode="numeric" bind:value={ePrice} placeholder="cth. 750000" />
									</div>
									<div class="field">
										<label for="e-url-{item.id}">Tautan toko (opsional, https://)</label>
										<input id="e-url-{item.id}" type="url" bind:value={eStoreURL} maxlength={500} placeholder="https://…" />
									</div>
									<div class="field">
										<label for="e-note-{item.id}">Catatan (opsional)</label>
										<input id="e-note-{item.id}" type="text" bind:value={eNote} maxlength={500} placeholder="cth. Warna putih, ukuran M" />
									</div>
									<div class="btn-row">
										<button class="btn btn-primary btn-sm" type="submit" disabled={eSaving || !eName.trim()}>
											{eSaving ? 'Menyimpan…' : 'Simpan'}
										</button>
										<button class="btn btn-ghost btn-sm" type="button" onclick={() => (editingId = '')}>Batal</button>
									</div>
								</form>
							{:else}
								<div>
									<strong>{item.name}</strong>
									{#if item.claimed}
										<span class="chip chip-green">Diklaim{item.claim_name ? ` ${item.claim_name}` : ''}</span>
									{:else}
										<span class="chip chip-grey">Belum diklaim</span>
									{/if}
									{#if item.estimated_price}
										<p class="small muted">Perkiraan {formatIDR(item.estimated_price)}</p>
									{/if}
									{#if item.note}<p class="small muted">{item.note}</p>{/if}
									{#if item.store_url}
										<p class="small"><a href={item.store_url} target="_blank" rel="noopener">Lihat di toko</a></p>
									{/if}
									{#if item.claimed_at}
										<p class="small muted">Diklaim {formatDateTime(item.claimed_at)}</p>
									{/if}
								</div>
								<div class="btn-row">
									{#if item.claimed}
										<button class="btn btn-ghost btn-sm" type="button" onclick={() => clearClaim(item)}>Lepas klaim</button>
									{/if}
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => startEdit(item)}>Ubah</button>
									<button class="btn btn-ghost btn-sm" type="button" onclick={() => removeItem(item)}>Hapus</button>
								</div>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}

			<form onsubmit={addRegistryItem} style="margin-top: 1rem">
				<h3>Tambah Barang</h3>
				<div class="field">
					<label for="r-name">Nama barang</label>
					<input id="r-name" type="text" bind:value={rName} maxlength={120} required placeholder="cth. Air Fryer 4L" />
				</div>
				<div class="field">
					<label for="r-price">Harga perkiraan (Rp, opsional)</label>
					<input id="r-price" type="text" inputmode="numeric" bind:value={rPrice} placeholder="cth. 750000" />
				</div>
				<div class="field">
					<label for="r-url">Tautan toko (opsional, https://)</label>
					<input id="r-url" type="url" bind:value={rStoreURL} maxlength={500} placeholder="https://…" />
				</div>
				<div class="field">
					<label for="r-note">Catatan (opsional)</label>
					<input id="r-note" type="text" bind:value={rNote} maxlength={500} placeholder="cth. Warna putih" />
				</div>
				<button class="btn btn-primary" type="submit" disabled={rSaving || !rName.trim()}>
					{rSaving ? 'Menyimpan…' : 'Tambah ke daftar'}
				</button>
			</form>
		</section>
	{/if}
</div>

<style>
	.field select {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.account-list {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.account-list li {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
		padding: 0.7rem 0;
		border-bottom: 1px solid var(--border);
		flex-wrap: wrap;
	}
	.account-list li:last-child {
		border-bottom: none;
	}
	.account-list p {
		margin: 0.2rem 0 0;
	}
	.account-number code {
		word-break: break-all;
		font-size: 0.95rem;
		background: var(--surface-muted);
		padding: 0.2rem 0.4rem;
		border-radius: 6px;
	}
	.btn-row {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		align-items: flex-start;
	}
	.edit-form {
		width: 100%;
	}
	.account-list .chip {
		margin-left: 0.4rem;
	}
</style>
