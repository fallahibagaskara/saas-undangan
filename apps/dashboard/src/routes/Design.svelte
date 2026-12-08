<!-- Design — daftar undangan milik user + masuk ke editor.
     Undangan dibuat otomatis saat order lunas; bila ada order lunas tanpa
     undangan, tombol "Buat dari template" / "Mulai dari kosong" memanggil
     POST /v1/invitations (yang kedua dengan mode "kosong", Fase B §4.4). -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from '../lib/router';
	import { api, ApiError } from '../lib/api';
	import { formatDateTime } from '../lib/format';
	import type { InvitationDTO, OrderDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let invitations = $state<InvitationDTO[]>([]);
	let orders = $state<OrderDTO[]>([]);
	let creating = $state(false);

	const paidOrdersWithoutInvitation = $derived(
		orders.filter(
			(o) =>
				(o.status === 'paid' || o.status === 'fulfilled') &&
				!invitations.some((inv) => inv.order_id === o.id)
		)
	);

	async function load() {
		loading = true;
		error = '';
		try {
			const [inv, ord] = await Promise.all([api.listInvitations(), api.listOrders()]);
			invitations = inv.items ?? [];
			orders = ord.orders ?? [];
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat undangan.';
		} finally {
			loading = false;
		}
	}

	async function createFromOrder(orderId: string, mode?: 'kosong') {
		creating = true;
		error = '';
		try {
			await api.createInvitation(orderId, undefined, undefined, mode);
			await load();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal membuat undangan.';
		} finally {
			creating = false;
		}
	}

	function statusChip(status: string): string {
		if (status === 'published') return 'chip-green';
		if (status === 'suspended') return 'chip-red';
		return 'chip-grey';
	}
	function statusLabel(status: string): string {
		if (status === 'published') return 'Terbit';
		if (status === 'suspended') return 'Suspend';
		if (status === 'expired') return 'Kedaluwarsa';
		return 'Draf';
	}

	onMount(load);
</script>

<div class="page">
	<div class="page-head">
		<h1>Design</h1>
		<p>Pilih tema, atur section undangan, dan lihat pratinjau persis seperti yang dilihat tamu — pratinjau memakai render sungguhan dari renderer Go.</p>
	</div>

	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="muted" role="status">Memuat undangan…</p>
	{:else if invitations.length === 0}
		<section class="card">
			<h2>Belum ada undangan</h2>
			<p class="muted">
				Undangan dibuat otomatis begitu pesanan paketmu lunas. Beli paket dulu,
				lalu kembali ke sini untuk mendesain undanganmu.
			</p>
			<a class="btn btn-primary" href="/paket" use:link>Lihat paket</a>
		</section>
		{#if paidOrdersWithoutInvitation.length > 0}
			<section class="card" style="margin-top: 1rem">
				<h2>Pesanan lunas tanpa undangan</h2>
				<p class="muted small">
					Seharusnya undangan dibuat otomatis saat pembayaran lunas. Bila ada yang
					terlewat, buat manual dari sini. Pilih caranya: <strong>dari template</strong>
					(susunan section bawaan, tinggal isi &amp; terbitkan) atau
					<strong>mulai dari kosong</strong> (undangan lahir dengan cover saja —
					susun sendiri section dan Block Bebas-mu dari nol).
				</p>
				{#each paidOrdersWithoutInvitation as o (o.id)}
					<div class="order-row">
						<span>{o.public_code} · {o.package_code}</span>
						<span class="order-actions">
							<button class="btn btn-ghost btn-sm" type="button" onclick={() => createFromOrder(o.id)} disabled={creating}>
								Buat dari template
							</button>
							<button class="btn btn-ghost btn-sm" type="button" onclick={() => createFromOrder(o.id, 'kosong')} disabled={creating}>
								Mulai dari kosong
							</button>
						</span>
					</div>
				{/each}
			</section>
		{/if}
	{:else}
		{#each invitations as inv (inv.id)}
			<section class="card inv-card">
				<div class="inv-line">
					<div>
						<h2>{inv.title || 'Undangan'}</h2>
						<p class="muted small">
							<code>{inv.slug}</code> · versi {inv.current_version}
							{#if inv.published_at} · terbit {formatDateTime(inv.published_at)}{/if}
						</p>
					</div>
					<span class="chip {statusChip(inv.status)}">{statusLabel(inv.status)}</span>
				</div>
				<div class="inv-actions">
					<a class="btn btn-primary" href="/design/{inv.id}" use:link>Buka editor</a>
					{#if inv.status === 'published'}
						<a class="btn btn-ghost" href="/i/{inv.slug}" target="_blank" rel="noopener">Lihat publik ↗</a>
					{:else if inv.status === 'suspended'}
						<span class="small muted inv-note">Di-suspend — halaman publik nonaktif</span>
					{:else if inv.status === 'expired'}
						<span class="small muted inv-note">Kedaluwarsa — halaman publik sudah tidak aktif</span>
					{:else}
						<span class="small muted inv-note">Belum terbit — halaman publik belum aktif, terbitkan dari editor</span>
					{/if}
				</div>
			</section>
		{/each}
	{/if}
</div>

<style>
	.inv-card {
		margin-bottom: 1rem;
	}
	.inv-line {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
		margin-bottom: 0.9rem;
	}
	.inv-line h2 {
		margin-bottom: 0.2rem;
	}
	.inv-actions {
		display: flex;
		gap: 0.6rem;
		flex-wrap: wrap;
		align-items: center;
	}
	.inv-note {
		align-self: center;
	}
	.order-row {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		padding: 0.6rem 0;
		border-bottom: 1px solid var(--border);
	}
	.order-actions {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
</style>
