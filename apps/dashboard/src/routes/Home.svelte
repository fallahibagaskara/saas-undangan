<script lang="ts">
	import { onMount } from 'svelte';
	import { link } from 'svelte-spa-router';
	import Checklist, { type Step } from '../lib/components/Checklist.svelte';
	import { api, ApiError } from '../lib/api';
	import { user } from '../lib/session';
	import { formatIDR, formatDate, orderStatusLabel, orderStatusChip } from '../lib/format';
	import type { InvitationDTO, OrderDTO, PackageDTO } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let packages = $state<PackageDTO[]>([]);
	let orders = $state<OrderDTO[]>([]);
	let invitations = $state<InvitationDTO[]>([]);
	let hasEventData = $state(false);
	let totalGuests = $state(0);
	let attendingCount = $state(0);
	let accountsCount = $state(0);

	const paidOrder = $derived(
		orders.find((o) => o.status === 'paid' || o.status === 'fulfilled') ?? null
	);
	const pendingOrder = $derived(orders.find((o) => o.status === 'pending_payment') ?? null);
	// Paket aktif dipetakan dari package_id undangan dulu (paling andal —
	// order seed QA lama tidak membawa package_code di snapshot-nya),
	// fallback ke package_code order.
	const activePackage = $derived.by(() => {
		const first = invitations[0];
		if (first?.package_id) {
			const byId = packages.find((p) => p.id === first.package_id) ?? null;
			if (byId) return byId;
		}
		if (!paidOrder) return null;
		return packages.find((p) => p.code === paidOrder.package_code) ?? null;
	});

	const anyPublished = $derived(invitations.some((i) => i.status === 'published'));
	const firstInvitation = $derived(invitations[0] ?? null);

	const steps = $derived<Step[]>([
		{
			title: 'Pilih Paket',
			desc: paidOrder
				? `Paket ${activePackage?.name ?? paidOrder.package_code} sudah aktif.`
				: pendingOrder
					? 'Pesananmu menunggu pembayaran — selesaikan untuk mengaktifkan paket.'
					: 'Pilih paket sesuai kebutuhanmu. Bisa di-upgrade kapan saja.',
			state: paidOrder ? 'done' : pendingOrder ? 'current' : 'current',
			href: '/paket'
		},
		{
			title: 'Buat Acara',
			desc: hasEventData
				? 'Nama mempelai dan acara sudah terisi.'
				: firstInvitation
					? 'Isi nama mempelai, tanggal, dan tempat acara.'
					: 'Undangan dibuat otomatis setelah paket lunas.',
			state: hasEventData ? 'done' : firstInvitation ? 'current' : 'unlinked',
			href: firstInvitation ? `/design/${firstInvitation.id}` : '/design'
		},
		{
			title: 'Desain Undangan',
			desc: anyPublished
				? 'Undanganmu sudah terbit.'
				: firstInvitation
					? 'Pilih tema, atur section, dan isi galeri.'
					: 'Pilih tema, atur section, dan isi galeri.',
			state: anyPublished ? 'done' : firstInvitation ? 'current' : 'unlinked',
			href: firstInvitation ? `/design/${firstInvitation.id}` : '/design'
		},
		{
			title: 'Undang Tamu',
			desc:
				totalGuests > 0
					? `${totalGuests} tamu sudah terdaftar.`
					: 'Masukkan daftar tamu dan kirim undangan personal.',
			state: totalGuests > 0 ? 'done' : firstInvitation ? 'current' : 'unlinked',
			href: '/tamu'
		},
		{
			title: 'Publish',
			desc: anyPublished
				? 'Undanganmu sudah bisa disebar ke tamu.'
				: 'Terbitkan undangan ke alamat publikmu dan mulai sebar.',
			state: anyPublished ? 'done' : firstInvitation ? 'current' : 'unlinked',
			href: firstInvitation ? `/design/${firstInvitation.id}` : '/design'
		}
	]);

	onMount(async () => {
		try {
			const [pkgs, ords, invs] = await Promise.all([
				api.listPackages(),
				api.listOrders(),
				api.listInvitations()
			]);
			packages = pkgs.packages ?? [];
			orders = ords.orders ?? [];
			invitations = invs.items ?? [];
			// Statistik + kelengkapan acara dari data nyata (endpoint rilis
			// sprint Editor/Invitations — bukan angka palsu).
			if (invitations.length > 0) {
				const results = await Promise.all(
					invitations.map(async (inv) => {
						try {
							const [d, g, r] = await Promise.all([
								api.getInvitationData(inv.id),
								api.listGuests(inv.id),
								api.listRSVPs(inv.id)
							]);
							return { d, guests: g.total ?? g.items?.length ?? 0, attending: (r.items ?? []).filter((x) => x.attendance === 'attending').length, accounts: d?.accounts?.length ?? 0 };
						} catch {
							return null;
						}
					})
				);
				for (const res of results) {
					if (!res) continue;
					if (res.d?.brideName && res.d?.groomName) hasEventData = true;
					totalGuests += res.guests;
					attendingCount += res.attending;
					accountsCount += res.accounts;
				}
			}
		} catch (err) {
			error =
				err instanceof ApiError ? err.message : 'Gagal memuat data Beranda. Coba muat ulang.';
		} finally {
			loading = false;
		}
	});
</script>

<div class="page">
	<div class="page-head">
		<h1>Halo, {$user?.display_name ?? 'Kamu'}!</h1>
		<p>Ini ringkasan undanganmu. Langkah demi langkah, tanpa buru-buru.</p>
	</div>

	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="muted" role="status">Memuat data…</p>
	{:else}
		<!-- Kartu paket aktif -->
		<section class="card package-card" aria-label="Paket aktif">
			{#if activePackage && paidOrder}
				<div class="pkg-line">
					<div>
						<p class="small muted">Paket aktif</p>
						<h2>{activePackage.name}</h2>
						<p class="muted small">
							{formatIDR(activePackage.price_idr)} ·
							{activePackage.limits.active_months == null
								? 'aktif selamanya'
								: `aktif ${activePackage.limits.active_months} bulan`}
							{#if paidOrder.paid_at} · dibayar {formatDate(paidOrder.paid_at)}{/if}
						</p>
					</div>
					<span class="chip chip-green">Aktif</span>
				</div>
				<a class="btn btn-ghost" href="/paket" use:link>Lihat paket & pesanan</a>
			{:else if pendingOrder}
				<div class="pkg-line">
					<div>
						<p class="small muted">Pesanan terakhir</p>
						<h2>Menunggu pembayaran</h2>
						<p class="muted small">
							Kode {pendingOrder.public_code} · {formatIDR(pendingOrder.amount_idr)} ·
							<span class="chip {orderStatusChip(pendingOrder.status)}">
								{orderStatusLabel(pendingOrder.status)}
							</span>
						</p>
					</div>
				</div>
				<p class="small muted">
					Tautan bayar dikirim saat pesanan dibuat. Bila tautan kedaluwarsa, buat pesanan
					baru dari halaman Paket.
				</p>
				<a class="btn btn-primary" href="/paket" use:link>Ke halaman Paket</a>
			{:else}
				<h2>Belum ada paket aktif</h2>
				<p class="muted">
					Pilih paket dulu untuk mengaktifkan undanganmu. Kamu tetap bisa menjelajah
					dashboard sebelum membayar.
				</p>
				<a class="btn btn-primary" href="/paket" use:link>Lihat paket</a>
			{/if}
		</section>

		<!-- Statistik inti — tamu, RSVP, dan rekening amplop dari data nyata.
		     Rekap hadiah TERCATAT belum ada endpointnya, jadi kartu ketiga
		     menampilkan jumlah rekening amplop (data nyata), bukan hadiah. -->
		<section aria-label="Statistik" style="margin-top: 1rem">
			<div class="grid-stats">
				<div class="card stat">
					<p class="stat-label">Tamu undangan</p>
					<p class="stat-value">{invitations.length === 0 ? 'Segera hadir' : String(totalGuests)}</p>
					<p class="stat-note">
						{invitations.length === 0
							? 'Daftar tamu rilis bersama editor.'
							: `${totalGuests} tamu terdaftar di semua undangan.`}
					</p>
				</div>
				<div class="card stat">
					<p class="stat-label">RSVP hadir</p>
					<p class="stat-value">{invitations.length === 0 ? 'Segera hadir' : String(attendingCount)}</p>
					<p class="stat-note">
						{invitations.length === 0
							? 'Panel RSVP rilis bersama editor.'
							: 'Tamu yang mengonfirmasi hadir.'}
					</p>
				</div>
				<div class="card stat">
					<p class="stat-label">Rekening amplop</p>
					<p class="stat-value">
						{invitations.length === 0
							? 'Segera hadir'
							: accountsCount === 0
								? 'Belum ada'
								: String(accountsCount)}
					</p>
					<p class="stat-note">
						{invitations.length === 0
							? 'Rekening amplop rilis bersama editor.'
							: accountsCount === 0
								? 'Belum ada rekening amplop di undanganmu.'
								: `${accountsCount} rekening amplop terdaftar. Rekap hadiah tercatat menyusul (belum ada endpoint).`}
					</p>
				</div>
			</div>
		</section>

		<div style="margin-top: 1rem">
			<Checklist {steps} />
			<p class="small muted" style="margin-top: 0.6rem">
				Langkah “Buat Acara”, “Desain Undangan”, “Undang Tamu”, dan “Publish” sudah
				terhubung ke data nyata undanganmu.
			</p>
		</div>
	{/if}
</div>

<style>
	.package-card h2 {
		margin-bottom: 0.2rem;
	}
	.pkg-line {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
		margin-bottom: 0.9rem;
	}
	.stat {
		padding: 1rem 1.1rem;
	}
	.stat-label {
		font-size: 0.88rem;
		font-weight: 700;
		color: var(--ink-muted);
		margin-bottom: 0.2rem;
	}
	.stat-value {
		font-family: var(--font-display);
		font-size: 1.3rem;
		font-weight: 700;
		color: var(--pinus);
		margin-bottom: 0.2rem;
	}
	.stat-note {
		font-size: 0.85rem;
		color: var(--ink-muted);
		margin: 0;
	}
</style>
