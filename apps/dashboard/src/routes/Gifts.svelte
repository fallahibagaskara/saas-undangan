<!-- Hadiah — rekening amplop digital (E-Angpao) dari data undangan yang
     sebenarnya + Gift Registry (belum ada endpoint pencatatan hadiah, jadi
     bagian itu tetap jujur "Segera hadir" — tanpa angka palsu).
     Ubah rekening dilakukan di tab Data editor (dengan peringatan re-auth
     sesuai aturan keamanan Rizky); halaman ini hanya menampilkan. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from 'svelte-spa-router';
	import { api, ApiError } from '../lib/api';
	import type { InvitationAccount, InvitationDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let invitations = $state<InvitationDTO[]>([]);
	let selectedId = $state('');
	let accounts = $state<InvitationAccount[]>([]);
	let loadingAccounts = $state(false);
	let copied = $state('');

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
			<h2>Gift Registry</h2>
			<p class="empty-note">
				Segera hadir — daftar hadiah yang bisa dipilih tamu dan rekap hadiah yang
				sudah tercatat. Belum ada endpoint pencatatan hadiah di API, jadi bagian
				ini belum menampilkan angka apa pun.
			</p>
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
</style>
