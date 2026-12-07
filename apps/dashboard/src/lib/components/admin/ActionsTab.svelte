<!-- Tab Pengajuan — aksi order empat mata: daftar + setujui/tolak.
     Aturan server: pengaju TIDAK bisa menyetujui pengajuannya sendiri (403).
     UI menonaktifkan tombol untuk pengajuan sendiri dengan penjelasan, agar
     admin tidak perlu mencoba dan gagal. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../api';
	import { formatDateTime } from '../../format';
	import { user } from '../../session';
	import type { OrderActionDTO, OrderActionStatus } from '../../types';

	const PAGE_SIZE = 20;

	let loading = $state(true);
	let error = $state('');
	let items = $state<OrderActionDTO[]>([]);
	let total = $state(0);
	let statusFilter = $state<'' | OrderActionStatus>('pending');
	let offset = $state(0);

	let decidingId = $state('');
	let decideNote = $state('');
	let decideBusy = $state(false);
	let msg = $state('');
	let msgErr = $state('');

	async function load() {
		loading = true;
		error = '';
		try {
			const res = await api.adminListOrderActions(statusFilter, PAGE_SIZE, offset);
			items = res.items ?? [];
			total = res.total;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat pengajuan.';
		} finally {
			loading = false;
		}
	}

	onMount(load);

	function changeFilter() {
		offset = 0;
		load();
	}

	function isMine(a: OrderActionDTO): boolean {
		return $user !== null && a.requested_by === $user.id;
	}

	async function decide(a: OrderActionDTO, approve: boolean) {
		decideBusy = true;
		msg = '';
		msgErr = '';
		try {
			const out = await api.adminDecideOrderAction(a.id, approve, decideNote.trim() || undefined);
			msg = approve
				? `Pengajuan ${out.kind} disetujui dan dieksekusi (status: ${out.status}).`
				: `Pengajuan ${out.kind} ditolak (status: ${out.status}).`;
			decideNote = '';
			decidingId = '';
			load();
		} catch (err) {
			msgErr = err instanceof ApiError ? err.message : 'Gagal memutuskan pengajuan.';
		} finally {
			decideBusy = false;
		}
	}

	function kindLabel(kind: string): string {
		return kind === 'refund' ? 'Refund' : 'Aktivasi manual';
	}
</script>

<div class="field filter">
	<label for="admin-action-status">Status pengajuan</label>
	<select id="admin-action-status" bind:value={statusFilter} onchange={changeFilter}>
		<option value="pending">Menunggu persetujuan</option>
		<option value="executed">Dieksekusi</option>
		<option value="rejected">Ditolak</option>
		<option value="">Semua</option>
	</select>
</div>

{#if error}
	<div class="alert alert-error" role="alert">{error}</div>
{/if}
{#if msg}<div class="alert alert-ok" role="alert">{msg}</div>{/if}
{#if msgErr}<div class="alert alert-error" role="alert">{msgErr}</div>{/if}

{#if loading}
	<p class="muted" role="status">Memuat pengajuan…</p>
{:else if items.length === 0}
	<p class="empty-note">Tidak ada pengajuan {statusFilter ? `berstatus ${statusFilter}` : ''}.</p>
{:else}
	<p class="muted small">Menampilkan {items.length} dari {total} pengajuan.</p>
	<ul class="rows">
		{#each items as a (a.id)}
			<li class="row">
				<div class="row-main">
					<strong>{kindLabel(a.kind)}</strong> ·
					<span class="chip {a.status === 'pending' ? 'chip-gold' : a.status === 'executed' ? 'chip-green' : 'chip-red'}">{a.status}</span>
					<span class="muted small">order {a.order_id.slice(0, 8)}… · diajukan {formatDateTime(a.created_at)}</span>
					<p class="reason">{a.reason}</p>
					{#if a.decided_at}
						<p class="muted small">
							Diputuskan {formatDateTime(a.decided_at)}{a.execution_note ? ` — ${a.execution_note}` : ''}
						</p>
					{/if}
				</div>
				{#if a.status === 'pending'}
					<div class="row-actions">
						{#if isMine(a)}
							<p class="muted small">
								Ini pengajuanmu — kamu tidak bisa menyetujuinya sendiri (empat mata).
								Tunggu admin lain.
							</p>
						{:else if decidingId === a.id}
							<div class="field">
								<label for="decide-note-{a.id}">Catatan keputusan (opsional)</label>
								<input id="decide-note-{a.id}" bind:value={decideNote} maxlength="500" placeholder="Contoh: bukti refund terlampir" />
							</div>
							<button class="btn btn-primary btn-sm" type="button" disabled={decideBusy} onclick={() => decide(a, true)}>
								{decideBusy ? 'Memproses…' : 'Ya, setujui & eksekusi'}
							</button>
							<button class="btn btn-danger-ghost btn-sm" type="button" disabled={decideBusy} onclick={() => decide(a, false)}>
								Tolak
							</button>
							<button class="btn btn-ghost btn-sm" type="button" onclick={() => (decidingId = '')}>Batal</button>
						{:else}
							<button class="btn btn-primary btn-sm" type="button" onclick={() => (decidingId = a.id)}>Putuskan</button>
						{/if}
					</div>
				{/if}
			</li>
		{/each}
	</ul>
	<div class="pager">
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset === 0} onclick={() => { offset = Math.max(0, offset - PAGE_SIZE); load(); }}>← Sebelumnya</button>
		<span class="muted small">Halaman {Math.floor(offset / PAGE_SIZE) + 1}</span>
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset + items.length >= total} onclick={() => { offset += PAGE_SIZE; load(); }}>Berikutnya →</button>
	</div>
{/if}

<style>
	.filter select {
		width: 100%;
		min-height: 44px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
		font: inherit;
	}
	.rows {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.row {
		padding: 0.9rem 0;
		border-bottom: 1px solid var(--border);
	}
	.reason {
		margin: 0.4rem 0;
	}
	.row-actions {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
		margin-top: 0.6rem;
	}
	.pager {
		display: flex;
		gap: 0.8rem;
		align-items: center;
		margin-top: 0.8rem;
	}
</style>
