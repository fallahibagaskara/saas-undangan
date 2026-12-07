<script lang="ts">
	import { onMount } from 'svelte';
	import PackageCard from '../lib/components/PackageCard.svelte';
	import { api, ApiError } from '../lib/api';
	import { user } from '../lib/session';
	import { formatIDR, formatDateTime, orderStatusLabel, orderStatusChip } from '../lib/format';
	import type { OrderDTO, PackageDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let buyError = $state('');
	let packages = $state<PackageDTO[]>([]);
	let orders = $state<OrderDTO[]>([]);
	let buyingCode = $state<string | null>(null);

	const currentCode = $derived(
		orders.find((o) => o.status === 'paid' || o.status === 'fulfilled')?.package_code ?? null
	);

	onMount(async () => {
		try {
			const [pkgs, ords] = await Promise.all([api.listPackages(), api.listOrders()]);
			packages = (pkgs.packages ?? []).sort((a, b) => a.sort_order - b.sort_order);
			orders = ords.orders ?? [];
		} catch (err) {
			error =
				err instanceof ApiError ? err.message : 'Gagal memuat paket & pesanan. Coba muat ulang.';
		} finally {
			loading = false;
		}
	});

	async function buy(code: string) {
		buyError = '';
		buyingCode = code;
		try {
			// Server menghitung ulang harga dari paket & membekukan snapshot paket
			// di order; klien tidak pernah mengirim harga.
			const out = await api.createOrder(code, $user?.email ?? undefined);
			// Duitku POP: arahkan ke URL bayar yang dikembalikan server.
			window.location.href = out.payment_url;
		} catch (err) {
			buyError =
				err instanceof ApiError ? err.message : 'Gagal membuat pesanan. Coba lagi.';
			buyingCode = null;
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<h1>Paket & Pesanan</h1>
		<p>
			Harga sekali bayar per undangan. Pembayaran diproses Duitku (VA, QRIS, e-wallet,
			gerai retail, kartu) — status akhir pesanan ditentukan server dari Duitku.
		</p>
	</div>

	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}
	{#if buyError}
		<div class="alert alert-error" role="alert">{buyError}</div>
	{/if}

	{#if loading}
		<p class="muted" role="status">Memuat paket…</p>
	{:else}
		<section aria-label="Daftar paket">
			<div class="pkg-grid">
				{#each packages as pkg (pkg.code)}
					<PackageCard
						{pkg}
						current={pkg.code === currentCode}
						buying={buyingCode === pkg.code}
						onBuy={buy}
					/>
				{/each}
			</div>
			{#if packages.length === 0}
				<p class="empty-note">Belum ada paket aktif saat ini.</p>
			{/if}
		</section>

		<section aria-label="Riwayat pesanan" style="margin-top: 1.5rem">
			<h2>Riwayat pesanan</h2>
			{#if orders.length === 0}
				<p class="empty-note">Belum ada pesanan. Pesananmu akan tampil di sini.</p>
			{:else}
				<ul class="orders">
					{#each orders as o (o.id)}
						<li class="card order-row">
							<div class="order-main">
								<strong>{o.package_code}</strong>
								<span class="chip {orderStatusChip(o.status)}">
									{orderStatusLabel(o.status)}
								</span>
							</div>
							<p class="muted small num">
								{formatIDR(o.amount_idr)} · Kode {o.public_code} · dibuat {formatDateTime(
									o.created_at
								)}
								{#if o.paid_at} · dibayar {formatDateTime(o.paid_at)}{/if}
								{#if o.status === 'pending_payment' && o.expires_at}
									· bayar sebelum {formatDateTime(o.expires_at)}
								{/if}
							</p>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{/if}
</div>

<style>
	.pkg-grid {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0.9rem;
		align-items: stretch;
	}
	@media (max-width: 900px) {
		.pkg-grid {
			grid-template-columns: 1fr;
		}
	}
	.orders {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.order-row {
		margin-bottom: 0.75rem;
	}
	.order-row p {
		margin: 0.4rem 0 0;
	}
	.order-main {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.75rem;
	}
</style>
