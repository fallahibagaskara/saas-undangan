<!-- Panel Admin minimal (PRD-v2 §5.2) — hanya peran admin/support.
     Guard UI di sini + App.svelte hanya menyembunyikan halaman; penegakan
     sesungguhnya ada di server (peran + 2FA per panggilan API).
     Sebelum data admin dimuat, sesi harus menyelesaikan 2FA (TotpGate);
     tanpa itu server menjawab 403 di semua route /v1/admin/*. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from 'svelte-spa-router';
	import { api, ApiError } from '../lib/api';
	import { user } from '../lib/session';
	import type { AdminStats } from '../lib/types';
	import TotpGate from '../lib/components/admin/TotpGate.svelte';
	import UsersTab from '../lib/components/admin/UsersTab.svelte';
	import ActionsTab from '../lib/components/admin/ActionsTab.svelte';
	import AuditTab from '../lib/components/admin/AuditTab.svelte';
	import TotpTab from '../lib/components/admin/TotpTab.svelte';

	type Tab = 'users' | 'actions' | 'audit' | 'security';
	let tab = $state<Tab>('users');

	let verified = $state(false);
	let statsLoading = $state(false);
	let statsError = $state('');
	let stats = $state<AdminStats | null>(null);
	// Pesan sekali tampil (mis. konfirmasi disable 2FA) yang harus tetap
	// terlihat setelah tab yang menampilkannya dilepas (QA-ADMUI-03).
	let notice = $state('');

	// /v1/me mengisi totp_verified — sesi yang sudah menyelesaikan 2FA di
	// halaman login tidak perlu melewati gerbang lagi.
	onMount(() => {
		if ($user?.totp_verified) verified = true;
	});

	async function loadStats() {
		statsLoading = true;
		statsError = '';
		try {
			stats = await api.adminStats();
		} catch (err) {
			statsError = err instanceof ApiError ? err.message : 'Gagal memuat statistik.';
		} finally {
			statsLoading = false;
		}
	}

	function onVerified() {
		verified = true;
		notice = '';
		loadStats();
	}

	// Dipanggil TotpTab setelah 2FA berhasil dinonaktifkan: panel langsung
	// tertutup (gerbang setup TOTP tampil lagi) dan data admin yang sudah
	// dimuat dibersihkan (QA-ADMUI-03). Pesan sukses diteruskan ke notice
	// agar tetap terlihat di atas gerbang.
	function onTotpDisabled(message: string) {
		verified = false;
		stats = null;
		statsError = '';
		tab = 'users';
		notice = message;
	}
</script>

<div class="page">
	<div class="page-head">
		<h1>Panel Admin</h1>
		<p>Statistik platform, pengguna, pengajuan empat mata, audit log, dan keamanan akun admin.</p>
	</div>

	{#if !$user || ($user.role !== 'admin' && $user.role !== 'support')}
		<section class="card">
			<h2>Tidak ada akses</h2>
			<p class="muted">Halaman ini hanya untuk peran admin atau support.</p>
			<a class="btn btn-primary" href="/" use:link>Kembali ke Beranda</a>
		</section>
	{:else if !verified}
		{#if notice}<div class="alert alert-ok" role="alert">{notice}</div>{/if}
		<TotpGate onverified={onVerified} />
	{:else}
		{#if statsError}
			<div class="alert alert-error" role="alert">{statsError}</div>
		{/if}
		{#if statsLoading}
			<p class="muted" role="status">Memuat statistik…</p>
		{:else if stats}
			<div class="stat-grid">
				<div class="stat"><strong>{stats.users_total}</strong><span>Pengguna</span></div>
				<div class="stat"><strong>{stats.paid_orders}</strong><span>Order lunas</span></div>
				<div class="stat"><strong>{stats.published_invitations}</strong><span>Undangan terbit</span></div>
				<div class="stat"><strong>{stats.blast_messages_sent}</strong><span>Pesan blast terkirim</span></div>
				<div class="stat"><strong>{stats.pending_order_actions}</strong><span>Pengajuan menunggu</span></div>
			</div>
		{/if}

		<div class="tabs" role="tablist" aria-label="Bagian admin">
			<button role="tab" aria-selected={tab === 'users'} class:active={tab === 'users'} onclick={() => (tab = 'users')}>Pengguna</button>
			<button role="tab" aria-selected={tab === 'actions'} class:active={tab === 'actions'} onclick={() => (tab = 'actions')}>Pengajuan</button>
			<button role="tab" aria-selected={tab === 'audit'} class:active={tab === 'audit'} onclick={() => (tab = 'audit')}>Audit Log</button>
			<button role="tab" aria-selected={tab === 'security'} class:active={tab === 'security'} onclick={() => (tab = 'security')}>Keamanan</button>
		</div>

		{#key tab}
			{#if tab === 'users'}
				<UsersTab />
			{:else if tab === 'actions'}
				<ActionsTab />
			{:else if tab === 'audit'}
				<AuditTab />
			{:else}
				<TotpTab ondisabled={onTotpDisabled} />
			{/if}
		{/key}
	{/if}
</div>

<style>
	.stat-grid {
		display: grid;
		grid-template-columns: repeat(5, 1fr);
		gap: 0.7rem;
		margin-bottom: 1.2rem;
	}
	.stat {
		background: var(--surface);
		border: 1.5px solid var(--border);
		border-radius: var(--radius-card);
		padding: 0.9rem 0.7rem;
		text-align: center;
		box-shadow: var(--shadow-card);
	}
	.stat strong {
		display: block;
		font-family: var(--font-display);
		font-size: 1.5rem;
		color: var(--pinus);
	}
	.stat span {
		font-size: 0.85rem;
		color: var(--ink-muted);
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
		border-bottom-color: var(--emas);
	}
	@media (max-width: 900px) {
		.stat-grid {
			grid-template-columns: repeat(2, 1fr);
		}
	}
</style>
