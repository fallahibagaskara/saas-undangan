<!-- Tab Audit Log — daftar audit dengan filter action/actor + paginasi. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../api';
	import { formatDateTime } from '../../format';
	import type { AdminAuditRow } from '../../types';

	const PAGE_SIZE = 20;

	let loading = $state(true);
	let error = $state('');
	let items = $state<AdminAuditRow[]>([]);
	let total = $state(0);
	let action = $state('');
	let actionInput = $state('');
	let actor = $state('');
	let actorInput = $state('');
	let offset = $state(0);

	async function load() {
		loading = true;
		error = '';
		try {
			const res = await api.adminListAuditLogs(action, actor, PAGE_SIZE, offset);
			items = res.items ?? [];
			total = res.total;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat audit log.';
		} finally {
			loading = false;
		}
	}

	onMount(load);

	function applyFilter(e: SubmitEvent) {
		e.preventDefault();
		action = actionInput.trim();
		actor = actorInput.trim();
		offset = 0;
		load();
	}
</script>

<form class="filter-row" onsubmit={applyFilter}>
	<div class="field grow">
		<label for="admin-audit-action">Filter action (mis. admin.wa.unsuspended)</label>
		<input id="admin-audit-action" placeholder="kosong = semua" bind:value={actionInput} />
	</div>
	<div class="field grow">
		<label for="admin-audit-actor">Filter actor (UUID user)</label>
		<input id="admin-audit-actor" placeholder="kosong = semua" bind:value={actorInput} />
	</div>
	<button class="btn btn-primary" type="submit">Terapkan</button>
</form>

{#if error}
	<div class="alert alert-error" role="alert">{error}</div>
{/if}

{#if loading}
	<p class="muted" role="status">Memuat audit log…</p>
{:else if items.length === 0}
	<p class="empty-note">Tidak ada entri audit yang cocok.</p>
{:else}
	<p class="muted small">Menampilkan {items.length} dari {total} entri.</p>
	<div class="table-wrap">
		<table>
			<thead>
				<tr><th>Waktu</th><th>Action</th><th>Target</th><th>Actor</th></tr>
			</thead>
			<tbody>
				{#each items as row (row.id)}
					<tr>
						<td>{formatDateTime(row.created_at)}</td>
						<td><code>{row.action}</code></td>
						<td>{row.target_type} · <span class="muted small">{row.target_id.slice(0, 13)}…</span></td>
						<td><span class="muted small">{row.actor_user_id ? row.actor_user_id.slice(0, 13) + '…' : 'sistem'}</span></td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<div class="pager">
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset === 0} onclick={() => { offset = Math.max(0, offset - PAGE_SIZE); load(); }}>← Sebelumnya</button>
		<span class="muted small">Halaman {Math.floor(offset / PAGE_SIZE) + 1}</span>
		<button class="btn btn-ghost btn-sm" type="button" disabled={offset + items.length >= total} onclick={() => { offset += PAGE_SIZE; load(); }}>Berikutnya →</button>
	</div>
{/if}

<style>
	.filter-row {
		display: flex;
		gap: 0.6rem;
		align-items: flex-end;
		flex-wrap: wrap;
		margin-bottom: 1rem;
	}
	.grow {
		flex: 1;
		min-width: 200px;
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
</style>
