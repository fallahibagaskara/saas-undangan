<!-- Tab Pengguna — daftar user + detail + buka suspensi WA + ajukan aksi order.
     Paginasi server-side (limit/offset) sudah ditegakkan di endpoint list
     admin (diperbaiki QA-ADM-01) — UI mengirim limit/offset per halaman. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../api';
	import { formatDateTime, formatIDR, orderStatusLabel, orderStatusChip } from '../../format';
	import type { AdminUserDetail, AdminUserRow, OrderActionKind } from '../../types';

	const PAGE_SIZE = 20;

	let loading = $state(true);
	let error = $state('');
	let items = $state<AdminUserRow[]>([]);
	let total = $state(0);
	let q = $state('');
	let qInput = $state('');
	let offset = $state(0);

	// Detail user terpilih
	let detail = $state<AdminUserDetail | null>(null);
	let detailLoading = $state(false);
	let detailError = $state('');
	let actionMsg = $state('');
	let actionErr = $state('');

	// Form ajukan aksi order (empat mata)
	let actionOrderId = $state('');
	let actionKind = $state<OrderActionKind>('refund');
	let actionReason = $state('');
	let actionBusy = $state(false);
	let confirmUnsuspend = $state(false);
	let unsuspendBusy = $state(false);

	async function load() {
		loading = true;
		error = '';
		try {
			const res = await api.adminListUsers(q, PAGE_SIZE, offset);
			items = res.items ?? [];
			total = res.total;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat daftar pengguna.';
		} finally {
			loading = false;
		}
	}

	onMount(load);

	function search(e: SubmitEvent) {
		e.preventDefault();
		q = qInput.trim();
		offset = 0;
		load();
	}

	function nextPage() {
		offset += PAGE_SIZE;
		load();
	}

	function prevPage() {
		offset = Math.max(0, offset - PAGE_SIZE);
		load();
	}

	async function openDetail(id: string) {
		detail = null;
		detailError = '';
		actionMsg = '';
		actionErr = '';
		actionOrderId = '';
		confirmUnsuspend = false;
		detailLoading = true;
		try {
			detail = await api.adminGetUser(id);
		} catch (err) {
			detailError = err instanceof ApiError ? err.message : 'Gagal memuat detail pengguna.';
		} finally {
			detailLoading = false;
		}
	}

	async function unsuspend() {
		if (!detail) return;
		unsuspendBusy = true;
		actionErr = '';
		try {
			await api.adminUnsuspendWA(detail.user.id);
			actionMsg = 'Suspensi WA dibuka. Pengguna bisa mengirim blast lagi.';
			detail.user.wa_suspended_at = null;
			confirmUnsuspend = false;
		} catch (err) {
			actionErr = err instanceof ApiError ? err.message : 'Gagal membuka suspensi WA.';
		} finally {
			unsuspendBusy = false;
		}
	}

	async function requestAction(e: SubmitEvent) {
		e.preventDefault();
		if (!actionOrderId || !actionReason.trim()) return;
		actionBusy = true;
		actionErr = '';
		actionMsg = '';
		try {
			await api.adminRequestOrderAction(actionOrderId, actionKind, actionReason.trim());
			actionMsg =
				'Pengajuan dibuat — butuh persetujuan admin lain sebelum dieksekusi (empat mata). Lihat tab Pengajuan.';
			actionReason = '';
			actionOrderId = '';
		} catch (err) {
			actionErr = err instanceof ApiError ? err.message : 'Gagal membuat pengajuan.';
		} finally {
			actionBusy = false;
		}
	}
</script>

<form class="search-row" onsubmit={search}>
	<div class="field grow">
		<label for="admin-user-q">Cari pengguna (email / nama)</label>
		<input id="admin-user-q" type="search" placeholder="nama@contoh.id" bind:value={qInput} />
	</div>
	<button class="btn btn-primary" type="submit">Cari</button>
</form>

{#if error}
	<div class="alert alert-error" role="alert">{error}</div>
{/if}

{#if loading}
	<p class="muted" role="status">Memuat pengguna…</p>
{:else if items.length === 0}
	<p class="empty-note">Tidak ada pengguna yang cocok.</p>
{:else}
	<p class="muted small">Menampilkan {items.length} dari {total} pengguna.</p>
	<div class="table-wrap">
		<table>
			<thead>
				<tr><th>Pengguna</th><th>Peran</th><th>Status</th><th>WA</th><th>Terdaftar</th><th></th></tr>
			</thead>
			<tbody>
				{#each items as u (u.id)}
					<tr>
						<td>
							<strong>{u.display_name}</strong><br />
							<span class="muted small">{u.email ?? u.phone ?? '—'}</span>
						</td>
						<td><span class="chip {u.role === 'admin' ? 'chip-green' : u.role === 'support' ? 'chip-gold' : 'chip-grey'}">{u.role}</span></td>
						<td>{u.status}</td>
						<td>{u.wa_suspended_at ? 'Tersuspensi' : 'Aktif'}</td>
						<td>{formatDateTime(u.created_at)}</td>
						<td><button class="btn btn-ghost btn-sm" type="button" onclick={() => openDetail(u.id)}>Detail</button></td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<div class="pager">
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset === 0} onclick={prevPage}>← Sebelumnya</button>
		<span class="muted small">Halaman {Math.floor(offset / PAGE_SIZE) + 1}</span>
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset + items.length >= total} onclick={nextPage}>Berikutnya →</button>
	</div>
{/if}

{#if detailLoading}
	<p class="muted" role="status">Memuat detail…</p>
{:else if detailError}
	<div class="alert alert-error" role="alert">{detailError}</div>
{:else if detail}
	<section class="card detail">
		<h2>Detail — {detail.user.display_name}</h2>
		<p class="muted small">{detail.user.email ?? detail.user.phone ?? '—'} · peran {detail.user.role} · status {detail.user.status}</p>
		{#if actionMsg}<div class="alert alert-ok" role="alert">{actionMsg}</div>{/if}
		{#if actionErr}<div class="alert alert-error" role="alert">{actionErr}</div>{/if}
		<div class="stats-mini">
			<div><strong>{detail.orders_total}</strong><span>Order</span></div>
			<div><strong>{detail.invitations_total}</strong><span>Undangan</span></div>
			<div><strong>{detail.blasts_total}</strong><span>Blast</span></div>
			<div><strong>{detail.blast_sent_total}</strong><span>Pesan terkirim</span></div>
		</div>

		{#if detail.user.wa_suspended_at}
			<div class="alert alert-error" role="alert">
				WA tersuspensi sejak {formatDateTime(detail.user.wa_suspended_at)} — blast pengguna ini ditolak server.
			</div>
			{#if confirmUnsuspend}
				<p><strong>Buka suspensi WA pengguna ini?</strong> Pengguna bisa langsung mengirim blast lagi.</p>
				<button class="btn btn-primary btn-sm" type="button" disabled={unsuspendBusy} onclick={unsuspend}>
					{unsuspendBusy ? 'Memproses…' : 'Ya, buka suspensi'}
				</button>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => (confirmUnsuspend = false)}>Batal</button>
			{:else}
				<button class="btn btn-danger-ghost btn-sm" type="button" onclick={() => (confirmUnsuspend = true)}>
					Buka suspensi WA
				</button>
			{/if}
		{/if}

		<h3>Order ({detail.orders_total})</h3>
		{#if detail.orders.length === 0}
			<p class="muted">Belum ada order.</p>
		{:else}
			<ul class="rows">
				{#each detail.orders as o (o.id)}
					<li>
						<strong>{o.public_code}</strong> · {formatIDR(o.amount_idr)} ·
						<span class="chip {orderStatusChip(o.status)}">{orderStatusLabel(o.status)}</span>
						<span class="muted small">{formatDateTime(o.created_at)}</span>
						{#if o.status === 'paid' || o.status === 'fulfilled' || o.status === 'expired'}
							<button class="btn btn-ghost btn-sm" type="button" onclick={() => (actionOrderId = actionOrderId === o.id ? '' : o.id)}>
								{actionOrderId === o.id ? 'Tutup form' : 'Ajukan aksi'}
							</button>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}

		{#if actionOrderId}
			<form class="action-form" onsubmit={requestAction}>
				<h3>Ajukan aksi order (empat mata)</h3>
				<p class="muted small">
					Pengajuan ini <strong>tidak langsung dieksekusi</strong> — admin lain harus menyetujuinya
					di tab Pengajuan. Pengaju tidak bisa menyetujui pengajuannya sendiri.
				</p>
				<div class="field">
					<label for="admin-action-kind">Jenis aksi</label>
					<select id="admin-action-kind" bind:value={actionKind}>
						<option value="refund">Refund (kembalikan dana, tangguhkan undangan)</option>
						<option value="manual_activate">Aktivasi manual (late success: bayar sukses tapi order kedaluwarsa)</option>
					</select>
				</div>
				<div class="field">
					<label for="admin-action-reason">Alasan (wajib)</label>
					<textarea id="admin-action-reason" rows="2" maxlength="500" bind:value={actionReason} required placeholder="Contoh: pembayaran ganda terkonfirmasi di Duitku"></textarea>
				</div>
				<button class="btn btn-primary" type="submit" disabled={actionBusy || !actionReason.trim()}>
					{actionBusy ? 'Mengajukan…' : 'Ajukan'}
				</button>
			</form>
		{/if}

		<h3>Undangan ({detail.invitations_total})</h3>
		{#if detail.invitations.length === 0}
			<p class="muted">Belum ada undangan.</p>
		{:else}
			<ul class="rows">
				{#each detail.invitations as inv (inv.id)}
					<li>
						<strong>{inv.title || inv.slug}</strong> · <code>{inv.slug}</code> ·
						<span class="chip {inv.status === 'published' ? 'chip-green' : inv.status === 'suspended' ? 'chip-red' : 'chip-grey'}">{inv.status}</span>
						<span class="muted small">v{inv.current_version} · {formatDateTime(inv.created_at)}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/if}

<style>
	.search-row {
		display: flex;
		gap: 0.6rem;
		align-items: flex-end;
		margin-bottom: 1rem;
	}
	.grow {
		flex: 1;
	}
	.table-wrap {
		overflow-x: auto;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.95rem;
	}
	th,
	td {
		text-align: left;
		padding: 0.6rem 0.5rem;
		border-bottom: 1px solid var(--border);
		vertical-align: top;
	}
	th {
		color: var(--ink-muted);
		font-size: 0.85rem;
	}
	.pager {
		display: flex;
		gap: 0.8rem;
		align-items: center;
		margin-top: 0.8rem;
	}
	.detail {
		margin-top: 1.2rem;
	}
	.stats-mini {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 0.6rem;
		margin: 0.8rem 0;
	}
	.stats-mini div {
		background: var(--krem-soft);
		border-radius: var(--radius-btn);
		padding: 0.6rem;
		text-align: center;
	}
	.stats-mini strong {
		display: block;
		font-size: 1.25rem;
		color: var(--pinus);
	}
	.stats-mini span {
		font-size: 0.82rem;
		color: var(--ink-muted);
	}
	.rows {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.rows li {
		padding: 0.55rem 0;
		border-bottom: 1px solid var(--border);
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
	}
	.action-form {
		background: var(--krem-soft);
		border-radius: var(--radius-card);
		padding: 1rem;
		margin: 1rem 0;
	}
	.action-form textarea,
	.field select {
		width: 100%;
		min-height: 44px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
		font: inherit;
	}
	@media (max-width: 640px) {
		.stats-mini {
			grid-template-columns: repeat(2, 1fr);
		}
	}
</style>
