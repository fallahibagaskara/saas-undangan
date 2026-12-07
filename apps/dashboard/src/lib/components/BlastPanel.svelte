<!-- WA Blast — komposer + riwayat per undangan.
     Kuota & aturan ditegakkan server; panel ini hanya menampilkan estimasi
     jujur dari data tamu (nomor E.164, tanpa duplikat) — angka final selalu
     dari respons server setelah blast dibuat. -->
<script lang="ts">
	import { api, ApiError } from '../api';
	import { formatDate, formatDateTime } from '../format';
	import {
		BLAST_CATEGORIES,
		BLAST_SEGMENTS,
		blastStatusLabel,
		categoryMeta,
		estimateBlastRecipients,
		renderTemplatePreview,
		type BlastSegment
	} from '../blast';
	import type {
		BlastDTO,
		BlastDetail,
		GuestDTO,
		InvitationData,
		InvitationDTO,
		PackageDTO,
		RSVPDTO
	} from '../types';

	interface Props {
		invitationId: string;
	}
	let { invitationId }: Props = $props();

	let loading = $state(true);
	let error = $state('');
	let invitation = $state<InvitationDTO | null>(null);
	let data = $state<InvitationData | null>(null);
	let packages = $state<PackageDTO[]>([]);
	let guests = $state<GuestDTO[]>([]);
	let rsvps = $state<RSVPDTO[]>([]);
	let checkedInIds = $state<Set<string>>(new Set());
	let blasts = $state<BlastDTO[]>([]);
	let blastsCapped = $state(false);

	let category = $state<BlastDTO['category']>('invitation');
	let language = $state<'id' | 'en'>('id');
	let segment = $state<BlastSegment>('all');
	let confirmOpen = $state(false);
	let sending = $state(false);
	let sendError = $state('');
	let lastResult = $state<BlastDetail | null>(null);
	// Polling hasil blast: POST /blast mengembalikan status `queued` dengan
	// sent_count 0 (worker memproses asinkron ~1 detik kemudian). Tanpa
	// polling, alert menampilkan "0 terkirim" yang terbaca seperti gagal
	// (QA-BLASTUI-01). Poll tiap 1 detik sampai status final, maks 30 detik.
	let polling = $state(false);
	let pollTimedOut = $state(false);
	let pollSeq = 0;

	let detailId = $state<string | null>(null);
	let detail = $state<BlastDetail | null>(null);
	let detailError = $state('');

	let optPhone = $state('');
	let optReason = $state('');
	let optSaving = $state(false);
	let optMsg = $state('');

	// Paket undangan dipetakan lewat order (invitation.order_id ->
	// order.package_code -> daftar paket), seperti Beranda.
	let activePackage = $state<PackageDTO | null>(null);

	const quota = $derived(activePackage?.limits.wa_blast_quota ?? null);
	const dualLanguage = $derived(activePackage?.limits.dual_language === true);
	const consumed = $derived(blasts.reduce((s, b) => s + (b.quota_reserved ?? 0), 0));
	const remaining = $derived(quota == null ? null : Math.max(0, quota - consumed));

	const estimate = $derived(estimateBlastRecipients(guests, rsvps, checkedInIds, segment));
	const sendCount = $derived(
		remaining == null ? estimate.eligible : Math.min(estimate.eligible, remaining)
	);
	const overQuota = $derived(estimate.eligible - sendCount);

	const coupleName = $derived.by(() => {
		const b = data?.brideName?.trim();
		const g = data?.groomName?.trim();
		if (b && g) return `${b} & ${g}`;
		return invitation?.title ?? 'Mempelai';
	});
	const eventDate = $derived.by(() => {
		const ev = data?.events?.[0];
		if (ev?.date) return formatDate(ev.date);
		return 'tanggal acara';
	});
	const previewVars = $derived({
		guestName: guests.find((g) => g.phone)?.name ?? 'Nama Tamu',
		coupleName,
		eventDate,
		inviteLink: `${location.origin}/i/${invitation?.slug ?? 'undangan'}?t=…`
	});
	const preview = $derived(
		renderTemplatePreview(category, language, previewVars)
	);

	async function load() {
		loading = true;
		error = '';
		try {
			const [inv, pkgs, ords, g, r, c, bl] = await Promise.all([
				api.getInvitation(invitationId),
				api.listPackages(),
				api.listOrders(),
				api.listGuests(invitationId),
				api.listRSVPs(invitationId),
				api.listCheckins(invitationId),
				api.listBlasts(invitationId, 100)
			]);
			invitation = inv;
			packages = pkgs.packages ?? [];
			guests = g.items ?? [];
			rsvps = r.items ?? [];
			checkedInIds = new Set((c.items ?? []).map((i) => i.id));
			blasts = bl.items ?? [];
			blastsCapped = bl.items.length >= 100;
			// Paket dipetakan dari invitation.package_id (paling andal — order
			// seed QA lama tidak membawa package_code di snapshot-nya);
			// fallback ke order.package_code untuk undangan tanpa package_id.
			const order = (ords.orders ?? []).find((o) => o.id === inv.order_id);
			let found: PackageDTO | null = null;
			if (inv.package_id) {
				found = (pkgs.packages ?? []).find((p) => p.id === inv.package_id) ?? null;
			}
			if (!found && order) {
				found = (pkgs.packages ?? []).find((p) => p.code === order.package_code) ?? null;
			}
			activePackage = found;
			try {
				data = await api.getInvitationData(invitationId);
			} catch {
				data = null;
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat data blast.';
		} finally {
			loading = false;
		}
	}

	async function refreshBlasts() {
		try {
			const bl = await api.listBlasts(invitationId, 100);
			blasts = bl.items ?? [];
			blastsCapped = bl.items.length >= 100;
			if (detailId) {
				detail = await api.getBlast(invitationId, detailId);
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal menyegarkan riwayat blast.';
		}
	}

	const BLAST_FINAL = ['done', 'failed', 'partially_failed'];

	async function pollBlastResult(blastId: string) {
		const seq = ++pollSeq;
		polling = true;
		pollTimedOut = false;
		try {
			// Bila blast sudah final saat dibuat (jarang — worker sangat cepat),
			// langsung tampilkan angka final tanpa menunggu.
			if (lastResult && BLAST_FINAL.includes(lastResult.blast.status)) {
				await refreshBlasts();
				return;
			}
			for (let i = 0; i < 30; i++) {
				await new Promise((r) => setTimeout(r, 1000));
				if (seq !== pollSeq) return; // diganti kiriman baru / komponen lepas
				const d = await api.getBlast(invitationId, blastId);
				lastResult = d;
				if (BLAST_FINAL.includes(d.blast.status)) {
					await refreshBlasts();
					return;
				}
			}
			// Timeout: worker belum selesai — jangan tampilkan angka sementara.
			pollTimedOut = true;
			await refreshBlasts();
		} catch {
			// Polling gagal (mis. jaringan) — angka final bisa dilihat di riwayat.
			pollTimedOut = true;
		} finally {
			if (seq === pollSeq) polling = false;
		}
	}

	async function sendBlast() {
		if (sendCount <= 0) return;
		sending = true;
		sendError = '';
		try {
			const ids = segment === 'all' ? undefined : estimate.eligibleGuestIds;
			const res = await api.createBlast(invitationId, category, language, ids);
			lastResult = res;
			confirmOpen = false;
			sending = false;
			await pollBlastResult(res.blast.id);
		} catch (err) {
			sendError = err instanceof ApiError ? err.message : 'Gagal membuat blast.';
		} finally {
			sending = false;
		}
	}

	async function toggleDetail(b: BlastDTO) {
		if (detailId === b.id) {
			detailId = null;
			detail = null;
			return;
		}
		detailId = b.id;
		detailError = '';
		try {
			detail = await api.getBlast(invitationId, b.id);
		} catch (err) {
			detailError = err instanceof ApiError ? err.message : 'Gagal memuat detail blast.';
		}
	}

	async function saveOptOut(e: SubmitEvent) {
		e.preventDefault();
		if (!optPhone.trim()) return;
		optSaving = true;
		optMsg = '';
		try {
			await api.optOutWA(optPhone.trim(), optReason.trim() || undefined);
			optMsg = `Nomor ${optPhone.trim()} tidak akan menerima blast berikutnya.`;
			optPhone = '';
			optReason = '';
		} catch (err) {
			optMsg = err instanceof ApiError ? err.message : 'Gagal mencatat opt-out.';
		} finally {
			optSaving = false;
		}
	}

	$effect(() => {
		load();
		// Batalkan polling bila komponen dilepas (navigasi) agar loop tidak
		// lagi menyentuh state yang sudah tidak ada.
		return () => {
			pollSeq++;
		};
	});
	// EN butuh dual language — bila paket tidak mendukung, kembalikan ke ID.
	$effect(() => {
		if (language === 'en' && activePackage && !dualLanguage) language = 'id';
	});
</script>

{#if loading}
	<p class="muted" role="status">Memuat data blast…</p>
{:else}
	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	<!-- Kuota -->
	<section class="card" aria-label="Kuota WA Blast">
		<h3>Kuota WA Blast</h3>
		{#if activePackage && quota != null}
			<p class="quota-line">
				<strong>{remaining} / {quota}</strong> pesan tersisa untuk undangan ini
				<span class="muted small">· {consumed} sudah dipakai · paket {activePackage.name}</span>
			</p>
			{#if blastsCapped}
				<p class="small muted">
					Riwayat menampilkan 100 blast terakhir — hitungan kuota bisa kurang dari
					sebenarnya bila blast sudah lebih dari 100.
				</p>
			{/if}
			{#if remaining === 0}
				<p class="small">
					Kuota habis. Tambah kuota lewat add-on WA Blast di halaman Paket, atau
					upgrade paket.
				</p>
			{/if}
		{:else if activePackage}
			<p class="muted">Paket {activePackage.name} tidak memiliki kuota WA Blast.</p>
		{:else}
			<p class="muted">Paket undangan ini belum bisa ditentukan — kuota tidak diketahui.</p>
		{/if}
		<p class="small muted">
			Pesan hanya dikirim lewat template WhatsApp yang sudah disetujui Meta. Sampai
			persetujuan template ada, pengiriman berjalan lewat mode uji (stub) — tidak ada
			pesan nyata yang terkirim.
		</p>
	</section>

	<!-- Komposer -->
	<section class="card" aria-label="Buat WA Blast" style="margin-top: 1rem">
		<h3>Buat WA Blast</h3>
		<div class="form-grid">
			<div class="field">
				<label for="blast-cat">Kategori pesan</label>
				<select id="blast-cat" bind:value={category}>
					{#each BLAST_CATEGORIES as c (c.id)}
						<option value={c.id}>{c.label}</option>
					{/each}
				</select>
			</div>
			<div class="field">
				<label for="blast-lang">Bahasa</label>
				<select id="blast-lang" bind:value={language}>
					<option value="id">Bahasa Indonesia</option>
					<option value="en" disabled={!dualLanguage}>
						English {dualLanguage ? '' : '(butuh paket dual language)'}
					</option>
				</select>
				{#if !dualLanguage}
					<p class="hint">Bahasa Inggris terkunci — paket ini belum mendukung dual language (Tingkat 2+).</p>
				{/if}
			</div>
			<div class="field">
				<label for="blast-seg">Penerima</label>
				<select id="blast-seg" bind:value={segment}>
					{#each BLAST_SEGMENTS as s (s.id)}
						<option value={s.id}>{s.label}</option>
					{/each}
				</select>
				<p class="hint">{BLAST_SEGMENTS.find((s) => s.id === segment)?.hint}</p>
			</div>
		</div>

		<div class="estimate" role="status">
			<p>
				Perkiraan penerima: <strong>{sendCount} tamu</strong>
				{#if overQuota > 0}
					<span class="chip chip-gold">{overQuota} tertahan kuota</span>
				{/if}
			</p>
			<p class="small muted">
				Dari {estimate.segmentGuests} tamu di segmen ini: {estimate.eligible} punya nomor
				WA valid, {estimate.withoutPhone} tanpa nomor, {estimate.duplicates} nomor duplikat
				(dihitung sekali). Nomor yang pernah STOP (opt-out) dilewati server dan tidak
				memakan kuota — angka final ada di hasil setelah kirim.
			</p>
		</div>

		<div class="preview" aria-label="Pratinjau pesan">
			<p class="small muted">Pratinjau — template <code>{categoryMeta(category).templateName}</code> ({language === 'id' ? 'Bahasa Indonesia' : 'English'})</p>
			<p class="preview-body">{preview}</p>
			<p class="small muted">
				Contoh dengan tamu “{previewVars.guestName}”. Nama, tanggal, dan tautan
				personal diisi per tamu saat pengiriman.
			</p>
		</div>

		{#if sendError}
			<div class="alert alert-error" role="alert">{sendError}</div>
		{/if}

		{#if !confirmOpen}
			<button
				class="btn btn-primary"
				type="button"
				disabled={sendCount <= 0 || remaining === 0 || polling}
				onclick={() => (confirmOpen = true)}
			>
				Periksa & kirim ({sendCount} pesan)
			</button>
		{:else}
			<div class="alert alert-info" role="alert">
				<p>
					<strong>Kirim {sendCount} pesan {categoryMeta(category).label} ({language === 'id' ? 'Bahasa Indonesia' : 'English'})?</strong>
				</p>
				<p class="small">
					Biaya WhatsApp (bila sudah live) dihitung per pesan terkirim. Pesan yang
					gagal tetap tercatat di riwayat. Tindakan ini tidak bisa dibatalkan setelah
					terkirim.
				</p>
				<div class="confirm-actions">
					<button class="btn btn-primary" type="button" disabled={sending} onclick={sendBlast}>
						{sending ? 'Mengirim…' : `Ya, kirim ${sendCount} pesan`}
					</button>
					<button class="btn btn-ghost" type="button" disabled={sending} onclick={() => (confirmOpen = false)}>
						Batal
					</button>
				</div>
			</div>
		{/if}

		{#if lastResult}
			{#if polling}
				<div class="alert alert-info" role="status">
					<p>
						<strong>Blast dibuat dan sedang diproses…</strong>
					</p>
					<p class="small">
						Mengirim {lastResult.blast.total} pesan — angka final akan tampil di sini
						setelah pengiriman selesai.
					</p>
				</div>
			{:else if pollTimedOut}
				<div class="alert alert-info" role="status">
					<p>
						<strong>Blast dibuat dan sedang diproses</strong> — segarkan riwayat
						untuk melihat hasil.
					</p>
				</div>
			{:else}
				<div class="alert alert-ok" role="status">
					<p>
						<strong>Blast selesai:</strong> {lastResult.blast.sent_count} terkirim,
						{lastResult.blast.failed_count} gagal, {lastResult.blast.skipped_count} dilewati
						· status {blastStatusLabel(lastResult.blast.status)}.
					</p>
				</div>
			{/if}
		{/if}
	</section>

	<!-- Riwayat -->
	<section class="card" aria-label="Riwayat WA Blast" style="margin-top: 1rem">
		<div class="card-head">
			<h3>Riwayat Blast ({blasts.length})</h3>
			<button class="btn btn-ghost btn-sm" type="button" onclick={refreshBlasts}>Segarkan</button>
		</div>
		{#if blasts.length === 0}
			<p class="empty-note">Belum ada blast untuk undangan ini.</p>
		{:else}
			<ul class="blast-list">
				{#each blasts as b (b.id)}
					<li>
						<div class="blast-row">
							<div>
								<strong>{categoryMeta(b.category).label}</strong>
								<span class="chip {b.status === 'done' ? 'chip-green' : b.status === 'failed' ? 'chip-red' : 'chip-gold'}">
									{blastStatusLabel(b.status)}
								</span>
								<p class="small muted">
									{b.language === 'id' ? 'Bahasa Indonesia' : 'English'} · {b.sent_count} terkirim ·
									{b.failed_count} gagal · {b.skipped_count} dilewati ·
									{formatDateTime(b.created_at)}
								</p>
							</div>
							<button class="btn btn-ghost btn-sm" type="button" onclick={() => toggleDetail(b)}>
								{detailId === b.id ? 'Tutup' : 'Detail'}
							</button>
						</div>
						{#if detailId === b.id}
							{#if detailError}
								<div class="alert alert-error" role="alert">{detailError}</div>
							{:else if detail}
								<ul class="recipient-list">
									{#each detail.recipients as r (r.id)}
										<li>
											<code class="small">{r.phone_e164}</code>
											<span class="chip {r.status === 'sent' ? 'chip-green' : r.status === 'failed' ? 'chip-red' : 'chip-grey'}">
												{r.status}
											</span>
											{#if r.error}<span class="small muted">· {r.error}</span>{/if}
										</li>
									{/each}
								</ul>
							{:else}
								<p class="muted small">Memuat detail…</p>
							{/if}
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<!-- Opt-out -->
	<section class="card" aria-label="Berhenti kirim (opt-out)" style="margin-top: 1rem">
		<h3>Berhenti Kirim (STOP)</h3>
		<p class="small muted">
			Nomor yang dicatat di sini tidak akan menerima blast apa pun lagi, dari undangan
			maupun undangan lain di akun ini.
		</p>
		<form onsubmit={saveOptOut}>
			<div class="form-row">
				<div class="field">
					<label for="opt-phone">Nomor WhatsApp</label>
					<input id="opt-phone" type="tel" bind:value={optPhone} maxlength={20} placeholder="cth. +62812…" required />
				</div>
				<div class="field">
					<label for="opt-reason">Alasan (opsional)</label>
					<input id="opt-reason" type="text" bind:value={optReason} maxlength={120} placeholder="cth. Tamu minta berhenti" />
				</div>
			</div>
			<button class="btn btn-ghost" type="submit" disabled={optSaving || !optPhone.trim()}>
				{optSaving ? 'Menyimpan…' : 'Catat berhenti kirim'}
			</button>
			{#if optMsg}<p class="small" role="status" style="margin-top: 0.5rem">{optMsg}</p>{/if}
		</form>
	</section>
{/if}

<style>
	.quota-line {
		font-size: 1.05rem;
	}
	.form-grid {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0 1rem;
	}
	@media (max-width: 640px) {
		.form-grid {
			grid-template-columns: 1fr;
		}
	}
	.field select {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.estimate {
		background: var(--surface-muted);
		border-radius: var(--radius-card);
		padding: 0.8rem 1rem;
		margin: 0.9rem 0;
	}
	.estimate p {
		margin: 0.2rem 0;
	}
	.preview {
		border: 1.5px dashed var(--border);
		border-radius: var(--radius-card);
		padding: 0.8rem 1rem;
		margin-bottom: 0.9rem;
	}
	.preview-body {
		white-space: pre-wrap;
		word-break: break-word;
		margin: 0.4rem 0;
	}
	.confirm-actions {
		display: flex;
		gap: 0.6rem;
		margin-top: 0.7rem;
		flex-wrap: wrap;
	}
	.card-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
	}
	.card-head h3 {
		margin: 0;
	}
	.blast-list,
	.recipient-list {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.blast-list > li {
		padding: 0.7rem 0;
		border-bottom: 1px solid var(--border);
	}
	.blast-list > li:last-child {
		border-bottom: none;
	}
	.blast-row {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
	}
	.blast-row p {
		margin: 0.2rem 0 0;
	}
	.recipient-list li {
		padding: 0.35rem 0;
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
	}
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
</style>
