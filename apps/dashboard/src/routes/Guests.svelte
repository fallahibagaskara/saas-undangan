<!-- Tamu — pilih undangan, lalu kelola tamu + RSVP + ucapan, WA Blast,
     dan QR check-in (masing-masing sub-tab). -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from 'svelte-spa-router';
	import { api, ApiError } from '../lib/api';
	import GuestManager from '../lib/components/GuestManager.svelte';
	import BlastPanel from '../lib/components/BlastPanel.svelte';
	import CheckinPanel from '../lib/components/CheckinPanel.svelte';
	import type { InvitationDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let invitations = $state<InvitationDTO[]>([]);
	let selectedId = $state('');
	let subTab = $state<'guests' | 'blast' | 'checkin'>('guests');

	onMount(async () => {
		try {
			const inv = await api.listInvitations();
			invitations = inv.items ?? [];
			if (invitations.length > 0) selectedId = invitations[0].id;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat undangan.';
		} finally {
			loading = false;
		}
	});
</script>

<div class="page">
	<div class="page-head">
		<h1>Tamu</h1>
		<p>Daftar tamu, tautan undangan personal, RSVP, moderasi ucapan, WA Blast, dan QR check-in.</p>
	</div>

	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="muted" role="status">Memuat…</p>
	{:else if invitations.length === 0}
		<section class="card">
			<h2>Belum ada undangan</h2>
			<p class="muted">Tamu dikelola per undangan. Buat undangan dulu lewat pesanan paket yang lunas.</p>
			<a class="btn btn-primary" href="/design" use:link>Ke halaman Design</a>
		</section>
	{:else}
		<div class="field">
			<label for="guest-inv">Undangan</label>
			<select id="guest-inv" bind:value={selectedId}>
				{#each invitations as inv (inv.id)}
					<option value={inv.id}>{inv.title || inv.slug} ({inv.slug})</option>
				{/each}
			</select>
		</div>
		<div class="tabs" role="tablist" aria-label="Bagian tamu" style="margin-top: 1rem">
			<button role="tab" aria-selected={subTab === 'guests'} class:active={subTab === 'guests'} onclick={() => (subTab = 'guests')}>Tamu</button>
			<button role="tab" aria-selected={subTab === 'blast'} class:active={subTab === 'blast'} onclick={() => (subTab = 'blast')}>WA Blast</button>
			<button role="tab" aria-selected={subTab === 'checkin'} class:active={subTab === 'checkin'} onclick={() => (subTab = 'checkin')}>QR Check-in</button>
		</div>
		{#if selectedId}
			{#key selectedId + subTab}
				{#if subTab === 'guests'}
					<GuestManager invitationId={selectedId} />
				{:else if subTab === 'blast'}
					<BlastPanel invitationId={selectedId} />
				{:else}
					<CheckinPanel invitationId={selectedId} />
				{/if}
			{/key}
		{/if}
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
	.tabs {
		display: flex;
		gap: 0.4rem;
		border-bottom: 1.5px solid var(--border);
		margin-bottom: 1rem;
		overflow-x: auto;
	}
	.tabs button {
		border: none;
		background: none;
		padding: 0.7rem 0.9rem;
		min-height: 44px;
		font-weight: 700;
		color: var(--ink-muted);
		border-bottom: 3px solid transparent;
		cursor: pointer;
		white-space: nowrap;
	}
	.tabs button.active {
		color: var(--pinus);
		border-bottom-color: var(--gold);
	}
</style>
