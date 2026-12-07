<!-- Manajemen tamu satu undangan: tambah tamu + token (tampil SEKALI),
     daftar tamu + tautan personal, daftar RSVP, dan moderasi ucapan.
     Dipakai tab Tamu di Editor dan halaman /tamu. -->
<script lang="ts">
	import { api, ApiError } from '../api';
	import { attendanceLabel } from '../sections';
	import { formatDateTime } from '../format';
	import type { CreatedGuest, GuestDTO, RSVPDTO, WishDTO } from '../types';

	interface Props {
		invitationId: string;
	}
	let { invitationId }: Props = $props();

	let loading = $state(true);
	let error = $state('');
	let guests = $state<GuestDTO[]>([]);
	let rsvps = $state<RSVPDTO[]>([]);
	let wishes = $state<WishDTO[]>([]);
	let newGuest = $state<CreatedGuest | null>(null);
	let newGuestIsReissue = $state(false);
	let copied = $state('');
	let reissueBusy = $state('');
	let reissueError = $state('');

	let gName = $state('');
	let gPhone = $state('');
	let gGroup = $state('');
	let saving = $state(false);
	let formError = $state('');

	async function load() {
		loading = true;
		error = '';
		try {
			const [g, r, w] = await Promise.all([
				api.listGuests(invitationId),
				api.listRSVPs(invitationId),
				api.listWishes(invitationId)
			]);
			guests = g.items ?? [];
			rsvps = r.items ?? [];
			wishes = w.items ?? [];
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat data tamu.';
		} finally {
			loading = false;
		}
	}

	async function addGuest(e: SubmitEvent) {
		e.preventDefault();
		if (!gName.trim()) return;
		saving = true;
		formError = '';
		try {
			const created = await api.createGuest(
				invitationId,
				gName.trim(),
				gPhone.trim() || undefined,
				gGroup.trim() || undefined
			);
			newGuest = created;
			newGuestIsReissue = false;
			guests = [{ id: created.guest_id, name: created.name, phone: gPhone.trim() || undefined, group: gGroup.trim() || undefined, created_at: new Date().toISOString() }, ...guests];
			gName = '';
			gPhone = '';
			gGroup = '';
		} catch (err) {
			formError = err instanceof ApiError ? err.message : 'Gagal menambah tamu.';
		} finally {
			saving = false;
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

	async function reissueLink(g: GuestDTO) {
		const ok = confirm(
			`Ambil tautan undangan baru untuk ${g.name}? Tautan lama langsung tidak berlaku.`
		);
		if (!ok) return;
		reissueBusy = g.id;
		reissueError = '';
		try {
			newGuest = await api.reissueGuest(invitationId, g.id);
			newGuestIsReissue = true;
		} catch (err) {
			reissueError = err instanceof ApiError ? err.message : 'Gagal mengambil tautan baru.';
		} finally {
			reissueBusy = '';
		}
	}

	async function moderate(wish: WishDTO, visible: boolean) {
		try {
			await api.moderateWish(invitationId, wish.id, visible);
			wishes = wishes.map((w) => (w.id === wish.id ? { ...w, is_hidden: !visible } : w));
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memoderasi ucapan.';
		}
	}

	const attendingCount = $derived(rsvps.filter((r) => r.attendance === 'attending').length);
	const declinedCount = $derived(rsvps.filter((r) => r.attendance === 'declined').length);
	const pendingWishes = $derived(wishes.filter((w) => w.is_hidden).length);

	$effect(() => {
		load();
	});
</script>

{#if loading}
	<p class="muted" role="status">Memuat data tamu…</p>
{:else}
	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	<!-- Tambah tamu -->
	<section class="card" aria-label="Tambah tamu">
		<h3>Tambah Tamu</h3>
		<form onsubmit={addGuest}>
			<div class="field">
				<label for="guest-name">Nama tamu</label>
				<input id="guest-name" type="text" bind:value={gName} maxlength={120} required placeholder="cth. Keluarga Besar Hartono" />
			</div>
			<div class="form-row">
				<div class="field">
					<label for="guest-phone">No. WhatsApp (opsional)</label>
					<input id="guest-phone" type="tel" bind:value={gPhone} maxlength={30} placeholder="cth. 0812…" />
				</div>
				<div class="field">
					<label for="guest-group">Grup (opsional)</label>
					<input id="guest-group" type="text" bind:value={gGroup} maxlength={60} placeholder="cth. Keluarga" />
				</div>
			</div>
			{#if formError}<div class="alert alert-error" role="alert">{formError}</div>{/if}
			<button class="btn btn-primary" type="submit" disabled={saving || !gName.trim()}>
				{saving ? 'Menyimpan…' : 'Buat tautan undangan'}
			</button>
		</form>

		{#if newGuest}
			<div class="alert alert-ok token-box" role="status">
				<p><strong>Tautan untuk {newGuest.name} sudah jadi.</strong></p>
				<p class="token-line">
					<code>{newGuest.invite_url}</code>
				</p>
				<p class="small">
					Token undangan hanya ditampilkan <strong>sekali</strong> di sini — salin sekarang.
					{#if newGuestIsReissue}
						Ini tautan baru — tautan lama sudah tidak berlaku.
					{:else}
						Tautan ini tetap tersimpan di daftar tamu di bawah.
					{/if}
				</p>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(newGuest?.invite_url ?? '', 'tautan')}>
					{copied === 'tautan' ? '✓ Tersalin' : 'Salin tautan'}
				</button>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => (newGuest = null)}>Tutup</button>
			</div>
		{/if}
	</section>

	<!-- Daftar tamu -->
	<section class="card" aria-label="Daftar tamu" style="margin-top: 1rem">
		<h3>Daftar Tamu ({guests.length})</h3>
		{#if guests.length === 0}
			<p class="empty-note">Belum ada tamu. Tambah tamu di atas untuk membuat tautan personal.</p>
		{:else}
			<ul class="guest-list">
				{#each guests as g (g.id)}
					<li>
						<div class="guest-row">
							<div>
								<strong>{g.name}</strong>
								{#if g.group}<span class="chip chip-grey">{g.group}</span>{/if}
								<p class="small muted">
									{g.phone ?? 'Tanpa nomor WA'} · Ditambahkan {formatDateTime(g.created_at)}
								</p>
							</div>
							<button
								class="btn btn-ghost btn-sm"
								type="button"
								disabled={reissueBusy === g.id}
								onclick={() => reissueLink(g)}
							>
								{reissueBusy === g.id ? 'Mengambil…' : 'Tautan baru'}
							</button>
						</div>
					</li>
				{/each}
			</ul>
			{#if reissueError}
				<div class="alert alert-error" role="alert">{reissueError}</div>
			{/if}
			<p class="small muted">
				Tautan personal dibuat sekali saat tamu ditambahkan dan tokennya hanya tampil
				saat itu. Bila tautan hilang, pakai tombol “Tautan baru” — tautan lama
				langsung tidak berlaku, tetapi tamu tetap tercatat satu (tidak ganda).
			</p>
		{/if}
	</section>

	<!-- RSVP -->
	<section class="card" aria-label="RSVP" style="margin-top: 1rem">
		<h3>RSVP ({rsvps.length}) · Hadir {attendingCount} · Tidak hadir {declinedCount}</h3>
		{#if rsvps.length === 0}
			<p class="empty-note">Belum ada RSVP masuk. Tamu mengisi lewat undangan yang diterbitkan.</p>
		{:else}
			<ul class="guest-list">
				{#each rsvps as r (r.id)}
					<li>
						<div>
							<strong>{r.name}</strong>
							<span class="chip {r.attendance === 'attending' ? 'chip-green' : 'chip-red'}">
								{attendanceLabel(r.attendance)}
							</span>
							{#if r.attendance === 'attending' && r.guest_count > 1}
								<span class="small muted">· {r.guest_count} orang</span>
							{/if}
							<p class="small muted">{formatDateTime(r.created_at)}</p>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<!-- Ucapan / moderasi -->
	<section class="card" aria-label="Ucapan" style="margin-top: 1rem">
		<h3>Ucapan ({wishes.length}) · {pendingWishes} menunggu moderasi</h3>
		{#if wishes.length === 0}
			<p class="empty-note">Belum ada ucapan. Ucapan baru dari tamu masuk antrean di sini dan tidak tayang sebelum diterbitkan.</p>
		{:else}
			<ul class="guest-list">
				{#each wishes as w (w.id)}
					<li>
						<div>
							<strong>{w.name}</strong>
							{#if w.is_hidden}<span class="chip chip-gold">Menunggu moderasi</span>{:else}<span class="chip chip-green">Tayang</span>{/if}
							{#if w.has_link}<span class="chip chip-red">Ada tautan</span>{/if}
							<p>“{w.message}”</p>
							<p class="small muted">{formatDateTime(w.created_at)}</p>
							<button
								class="btn btn-ghost btn-sm"
								type="button"
								onclick={() => moderate(w, w.is_hidden)}
							>
								{w.is_hidden ? 'Terbitkan' : 'Sembunyikan'}
							</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/if}

<style>
	.form-row {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0 1rem;
	}
	@media (max-width: 640px) {
		.form-row {
			grid-template-columns: 1fr;
		}
	}
	.token-box {
		margin-top: 1rem;
	}
	.token-line code {
		word-break: break-all;
		font-size: 0.85rem;
		background: rgba(255, 255, 255, 0.6);
		padding: 0.2rem 0.4rem;
		border-radius: 6px;
	}
	.guest-list {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.guest-list li {
		padding: 0.7rem 0;
		border-bottom: 1px solid var(--border);
	}
	.guest-row {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
		flex-wrap: wrap;
	}
	.guest-list li:last-child {
		border-bottom: none;
	}
	.guest-list p {
		margin: 0.2rem 0 0;
	}
	.guest-list .chip {
		margin-left: 0.4rem;
	}
</style>
