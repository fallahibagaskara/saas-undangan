<!-- QR Check-in — kode QR per tamu, daftar kehadiran, check-in manual
     (tempel token/tautan hasil pindaian), dan PIN usher (gelombang 2):
     penerima tamu masuk di /usher dengan slug + PIN acara, tanpa sesi
     owner. PIN mentah hanya tampil sekali saat dibuat, seperti QR.
     Token QR mentah HANYA tampil sekali saat dibuat (seperti token
     undangan): begitu modal ditutup, QR hanya bisa ditampilkan lagi dengan
     membuat QR baru — token lama langsung tidak berlaku. -->
<script lang="ts">
	import QRCode from 'qrcode';
	import { api, ApiError } from '../api';
	import { formatDateTime } from '../format';
	import type {
		CheckinResultDTO,
		CreatedGuest,
		GuestDTO,
		InvitationDTO,
		PackageDTO,
		UsherPINStatusDTO
	} from '../types';

	interface Props {
		invitationId: string;
	}
	let { invitationId }: Props = $props();

	let loading = $state(true);
	let error = $state('');
	let invitation = $state<InvitationDTO | null>(null);
	let activePackage = $state<PackageDTO | null>(null);
	let guests = $state<GuestDTO[]>([]);
	let qrIssued = $state<Record<string, boolean>>({});
	let checkedIn = $state<Record<string, string>>({});
	let totalGuests = $state(0);
	let checkedInCount = $state(0);

	// Modal QR (token mentah hanya ada di sini, sekali). QR dirender sebagai
	// SVG (bukan canvas) — bisa dicetak tajam di ukuran apa pun dan tidak
	// butuh Canvas API.
	let qrModal = $state<{ guest: GuestDTO; payload: string; dataUrl: string; svg: string } | null>(null);
	let qrBusy = $state('');
	let qrError = $state('');

	// Tautan undangan (reissue — satu kali tampil).
	let linkBox = $state<CreatedGuest | null>(null);
	let linkBusy = $state('');
	let linkError = $state('');

	// Check-in manual (tempel token/tautan hasil pindaian).
	let scanInput = $state('');
	let scanBusy = $state(false);
	let scanResult = $state<CheckinResultDTO | null>(null);
	let scanError = $state('');

	let copied = $state('');

	// PIN usher (gelombang 2): status + PIN sekali-tampil + tautan /usher.
	let usherStatus = $state<UsherPINStatusDTO | null>(null);
	let usherPINOnce = $state('');
	let usherBusy = $state(false);
	let usherError = $state('');
	const usherLink = $derived(
		invitation ? `${window.location.origin}/usher?slug=${encodeURIComponent(invitation.slug)}` : ''
	);

	const qrAllowed = $derived(activePackage?.limits.qr_checkin === true);
	const notCheckedIn = $derived(guests.filter((g) => !checkedIn[g.id]));

	async function load() {
		loading = true;
		error = '';
		try {
			const [inv, pkgs, ords, g, c] = await Promise.all([
				api.getInvitation(invitationId),
				api.listPackages(),
				api.listOrders(),
				api.listGuests(invitationId),
				api.listCheckins(invitationId)
			]);
			invitation = inv;
			guests = g.items ?? [];
			totalGuests = c.total_guests;
			checkedInCount = c.checked_in;
			checkedIn = Object.fromEntries(
				(c.items ?? []).map((i) => [i.id, i.checked_in_at ?? ''])
			);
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
			// Status QR per tamu (hanya "sudah diterbitkan", tanpa token).
			const statuses = await Promise.all(
				guests.map(async (guest) => {
					try {
						const info = await api.getGuestQR(invitationId, guest.id);
						return [guest.id, info.issued] as const;
					} catch {
						return [guest.id, false] as const;
					}
				})
			);
			qrIssued = Object.fromEntries(statuses);
			try {
				usherStatus = await api.getUsherPIN(invitationId);
			} catch {
				usherStatus = null;
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat data check-in.';
		} finally {
			loading = false;
		}
	}

	async function refreshAttendance() {
		try {
			const c = await api.listCheckins(invitationId);
			totalGuests = c.total_guests;
			checkedInCount = c.checked_in;
			checkedIn = Object.fromEntries(
				(c.items ?? []).map((i) => [i.id, i.checked_in_at ?? ''])
			);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal menyegarkan daftar kehadiran.';
		}
	}

	async function makeQR(guest: GuestDTO) {
		if (qrIssued[guest.id]) {
			const ok = confirm(
				`Buat QR baru untuk ${guest.name}? QR lama langsung tidak berlaku.`
			);
			if (!ok) return;
		}
		qrBusy = guest.id;
		qrError = '';
		try {
			const res = await api.generateGuestQR(invitationId, guest.id);
			if (!res.payload) throw new Error('Server tidak mengembalikan isi QR.');
			const svg = await QRCode.toString(res.payload, {
				type: 'svg',
				margin: 1,
				errorCorrectionLevel: 'M'
			});
			const dataUrl = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
			qrIssued = { ...qrIssued, [guest.id]: true };
			qrModal = { guest, payload: res.payload, dataUrl, svg };
		} catch (err) {
			qrError = err instanceof ApiError ? err.message : 'Gagal membuat kode QR.';
		} finally {
			qrBusy = '';
		}
	}

	function downloadQR() {
		if (!qrModal) return;
		const blob = new Blob([qrModal.svg], { type: 'image/svg+xml' });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `qr-${qrModal.guest.name.replace(/\s+/g, '-').toLowerCase()}.svg`;
		a.click();
		URL.revokeObjectURL(url);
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

	async function reissueLink(guest: GuestDTO) {
		const ok = confirm(
			`Ambil tautan undangan baru untuk ${guest.name}? Tautan lama langsung tidak berlaku.`
		);
		if (!ok) return;
		linkBusy = guest.id;
		linkError = '';
		try {
			linkBox = await api.reissueGuest(invitationId, guest.id);
		} catch (err) {
			linkError = err instanceof ApiError ? err.message : 'Gagal mengambil tautan baru.';
		} finally {
			linkBusy = '';
		}
	}

	async function createUsherPIN() {
		if (usherStatus?.active) {
			const ok = confirm(
				'Buat PIN usher baru? PIN lama dan semua sesi usher yang sedang masuk langsung tidak berlaku.'
			);
			if (!ok) return;
		}
		usherBusy = true;
		usherError = '';
		try {
			const res = await api.createUsherPIN(invitationId);
			usherPINOnce = res.pin;
			usherStatus = res.status;
		} catch (err) {
			usherError = err instanceof ApiError ? err.message : 'Gagal membuat PIN usher.';
		} finally {
			usherBusy = false;
		}
	}

	async function disableUsherPIN() {
		const ok = confirm(
			'Nonaktifkan PIN usher? Semua usher yang sedang masuk langsung keluar dan PIN tidak bisa dipakai lagi.'
		);
		if (!ok) return;
		usherBusy = true;
		usherError = '';
		try {
			usherStatus = await api.disableUsherPIN(invitationId);
			usherPINOnce = '';
		} catch (err) {
			usherError = err instanceof ApiError ? err.message : 'Gagal menonaktifkan PIN usher.';
		} finally {
			usherBusy = false;
		}
	}

	async function doCheckin(e: SubmitEvent) {
		e.preventDefault();
		if (!scanInput.trim()) return;
		scanBusy = true;
		scanError = '';
		scanResult = null;
		try {
			scanResult = await api.checkinGuest(invitationId, scanInput.trim());
			scanInput = '';
			await refreshAttendance();
		} catch (err) {
			scanError = err instanceof ApiError ? err.message : 'Check-in gagal.';
		} finally {
			scanBusy = false;
		}
	}

	$effect(() => {
		load();
	});
</script>

{#if loading}
	<p class="muted" role="status">Memuat data check-in…</p>
{:else}
	{#if error}
		<div class="alert alert-error" role="alert">{error}</div>
	{/if}

	{#if activePackage && !qrAllowed}
		<section class="card" aria-label="QR Check-in terkunci">
			<h3>QR Check-in</h3>
			<p>
				Fitur ini tidak termasuk paket <strong>{activePackage.name}</strong>.
				QR check-in tersedia mulai Tingkat 2 — upgrade paket untuk mengaktifkannya.
			</p>
			<p class="small muted">
				Tamu tetap bisa RSVP lewat tautan undangan personal; yang terkunci hanya
				kode QR dan pencatatan kehadiran di pintu masuk.
			</p>
		</section>
	{:else}
		<!-- Ringkasan kehadiran -->
		<section class="card" aria-label="Kehadiran">
			<div class="card-head">
				<h3>Kehadiran · {checkedInCount} / {totalGuests} sudah check-in</h3>
				<button class="btn btn-ghost btn-sm" type="button" onclick={refreshAttendance}>Segarkan</button>
			</div>
			<p class="small muted">
				{notCheckedIn.length} tamu belum check-in. Check-in dicatat lewat pemindaian
				kode QR di bawah (atau tempel token di kolom “Check-in manual”).
			</p>
		</section>

		<!-- PIN usher -->
		<section class="card" aria-label="PIN usher" style="margin-top: 1rem">
			<h3>PIN Usher / Panitia</h3>
			<p class="small muted">
				Buat PIN acara agar penerima tamu bisa check-in dari perangkatnya sendiri
				di halaman usher — tanpa akun dan tanpa sesi kamu. Sesi usher berlaku
				12 jam dan hanya bisa check-in + melihat kehadiran undangan ini.
			</p>
			{#if usherError}
				<div class="alert alert-error" role="alert">{usherError}</div>
			{/if}
			{#if usherStatus?.active}
				<p>
					<span class="chip chip-green">PIN aktif</span>
					<span class="small muted">
						dibuat {formatDateTime(usherStatus.created_at)}
						{#if usherStatus.updated_at && usherStatus.updated_at !== usherStatus.created_at}
							· diganti {formatDateTime(usherStatus.updated_at)}
						{/if}
						· {usherStatus.active_sessions} sesi usher aktif
					</span>
				</p>
				{#if usherStatus.locked_until}
					<div class="alert alert-error" role="alert">
						Login usher sedang terkunci sampai {formatDateTime(usherStatus.locked_until)}
						karena terlalu banyak PIN salah. Buat PIN baru untuk membuka kunci sekarang.
					</div>
				{/if}
			{:else}
				<p><span class="chip chip-grey">PIN belum dibuat</span></p>
			{/if}
			{#if usherPINOnce}
				<div class="alert alert-ok token-box" role="status">
					<p><strong>PIN usher baru: <code class="pin-once">{usherPINOnce}</code></strong></p>
					<p class="small">
						PIN hanya ditampilkan <strong>sekali</strong> di sini — salin dan bagikan ke
						panitia sekarang. Tautan halaman usher:
					</p>
					<p class="token-line"><code>{usherLink}</code></p>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(usherPINOnce, 'pin-usher')}>
						{copied === 'pin-usher' ? '✓ PIN tersalin' : 'Salin PIN'}
					</button>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(usherLink, 'tautan-usher')}>
						{copied === 'tautan-usher' ? '✓ Tautan tersalin' : 'Salin tautan usher'}
					</button>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => (usherPINOnce = '')}>Tutup</button>
				</div>
			{:else if usherStatus?.active}
				<p class="small muted">
					Halaman usher: <span class="token-line"><code>{usherLink}</code></span>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(usherLink, 'tautan-usher')}>
						{copied === 'tautan-usher' ? '✓ Tersalin' : 'Salin tautan'}
					</button>
				</p>
			{/if}
			<div class="guest-actions" style="margin-top: 0.6rem">
				<button class="btn btn-primary btn-sm" type="button" disabled={usherBusy} onclick={createUsherPIN}>
					{usherBusy ? 'Memproses…' : usherStatus?.active ? 'Buat PIN baru' : 'Buat PIN usher'}
				</button>
				{#if usherStatus?.active}
					<button class="btn btn-danger-ghost btn-sm" type="button" disabled={usherBusy} onclick={disableUsherPIN}>
						Nonaktifkan PIN
					</button>
				{/if}
			</div>
		</section>

		<!-- Check-in manual -->
		<section class="card" aria-label="Check-in manual" style="margin-top: 1rem">
			<h3>Check-in Manual</h3>
			<p class="small muted">
				Tempel token QR atau tautan QR hasil pindaian (pemindai barcode bekerja
				sebagai keyboard). Sekali check-in, pindaian berikutnya untuk tamu yang
				sama tidak menambah hitungan.
			</p>
			<form onsubmit={doCheckin}>
				<div class="field">
					<label for="scan-token">Token / tautan QR</label>
					<input
						id="scan-token"
						type="text"
						bind:value={scanInput}
						placeholder="cth. 9f2c… atau /checkin?t=9f2c…"
						autocomplete="off"
						required
					/>
				</div>
				<button class="btn btn-primary" type="submit" disabled={scanBusy || !scanInput.trim()}>
					{scanBusy ? 'Mencatat…' : 'Catat check-in'}
				</button>
			</form>
			{#if scanError}
				<div class="alert alert-error" role="alert" style="margin-top: 0.8rem">{scanError}</div>
			{/if}
			{#if scanResult}
				<div class="alert alert-ok" role="status" style="margin-top: 0.8rem">
					<strong>{scanResult.name}</strong>
					{scanResult.already_checked_in
						? ` sudah check-in sebelumnya (${formatDateTime(scanResult.checked_in_at)}).`
						: ` berhasil check-in (${formatDateTime(scanResult.checked_in_at)}).`}
				</div>
			{/if}
		</section>

		<!-- Daftar tamu + QR -->
		<section class="card" aria-label="Kode QR tamu" style="margin-top: 1rem">
			<h3>Kode QR Tamu ({guests.length})</h3>
			{#if qrError}
				<div class="alert alert-error" role="alert">{qrError}</div>
			{/if}
			{#if guests.length === 0}
				<p class="empty-note">Belum ada tamu. Tambah tamu dulu di tab Tamu.</p>
			{:else}
				<ul class="guest-list">
					{#each guests as g (g.id)}
						<li>
							<div class="guest-row">
								<div>
									<strong>{g.name}</strong>
									{#if g.group}<span class="chip chip-grey">{g.group}</span>{/if}
									{#if checkedIn[g.id]}
										<span class="chip chip-green">Check-in {formatDateTime(checkedIn[g.id])}</span>
									{:else}
										<span class="chip chip-grey">Belum check-in</span>
									{/if}
									{#if qrIssued[g.id]}
										<span class="chip chip-gold">QR aktif</span>
									{/if}
									<p class="small muted">{g.phone ?? 'Tanpa nomor WA'}</p>
								</div>
								<div class="guest-actions">
									<button
										class="btn btn-ghost btn-sm"
										type="button"
										disabled={qrBusy === g.id}
										onclick={() => makeQR(g)}
									>
										{qrBusy === g.id ? 'Membuat…' : qrIssued[g.id] ? 'Buat QR baru' : 'Buat QR'}
									</button>
									<button
										class="btn btn-ghost btn-sm"
										type="button"
										disabled={linkBusy === g.id}
										onclick={() => reissueLink(g)}
									>
										Salin tautan undangan
									</button>
								</div>
							</div>
						</li>
					{/each}
				</ul>
			{/if}
			{#if linkError}
				<div class="alert alert-error" role="alert">{linkError}</div>
			{/if}
			{#if linkBox}
				<div class="alert alert-ok token-box" role="status">
					<p><strong>Tautan baru untuk {linkBox.name}.</strong></p>
					<p class="token-line"><code>{linkBox.invite_url}</code></p>
					<p class="small">
						Token hanya ditampilkan <strong>sekali</strong> di sini — salin sekarang.
						Tautan lama sudah tidak berlaku.
					</p>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(linkBox?.invite_url ?? '', 'tautan-qr')}>
						{copied === 'tautan-qr' ? '✓ Tersalin' : 'Salin tautan'}
					</button>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => (linkBox = null)}>Tutup</button>
				</div>
			{/if}
		</section>
	{/if}
{/if}

<!-- Modal QR -->
{#if qrModal}
	<div
		class="modal-backdrop"
		role="presentation"
		onclick={(e) => {
			if (e.target === e.currentTarget) qrModal = null;
		}}
		onkeydown={(e) => {
			if (e.key === 'Escape') qrModal = null;
		}}
	>
		<div
			class="modal card"
			role="dialog"
			aria-modal="true"
			tabindex="-1"
			aria-label="Kode QR {qrModal.guest.name}"
		>
			<h3>Kode QR — {qrModal.guest.name}</h3>
			<img src={qrModal.dataUrl} alt="Kode QR check-in {qrModal.guest.name}" width="256" height="256" />
			<p class="token-line small"><code>{qrModal.payload}</code></p>
			<p class="small muted">
				Kode ini hanya bisa ditampilkan <strong>sekarang</strong>. Bila ditutup tanpa
				disimpan, buat QR baru — QR lama langsung tidak berlaku.
			</p>
			<div class="modal-actions">
				<button class="btn btn-primary btn-sm" type="button" onclick={downloadQR}>Unduh SVG</button>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => copy(qrModal?.payload ?? '', 'qr')}>
					{copied === 'qr' ? '✓ Tersalin' : 'Salin tautan QR'}
				</button>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => (qrModal = null)}>Tutup</button>
			</div>
		</div>
	</div>
{/if}

<style>
	.card-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
	}
	.card-head h3 {
		margin: 0;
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
	.guest-list li:last-child {
		border-bottom: none;
	}
	.guest-row {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
		flex-wrap: wrap;
	}
	.guest-row p {
		margin: 0.2rem 0 0;
	}
	.guest-row .chip {
		margin-left: 0.4rem;
	}
	.guest-actions {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
	.token-box {
		margin-top: 1rem;
	}
	.pin-once {
		font-size: 1.15rem;
		letter-spacing: 0.08em;
	}
	.token-line code {
		word-break: break-all;
		font-size: 0.85rem;
		background: rgba(255, 255, 255, 0.6);
		padding: 0.2rem 0.4rem;
		border-radius: 6px;
	}
	.modal-backdrop {
		position: fixed;
		inset: 0;
		background: rgba(20, 20, 20, 0.55);
		display: flex;
		align-items: center;
		justify-content: center;
		padding: 1rem;
		z-index: 50;
	}
	.modal {
		max-width: 340px;
		width: 100%;
		text-align: center;
		padding: 1.4rem;
	}
	.modal img {
		display: block;
		margin: 0.8rem auto;
		border-radius: 8px;
	}
	.modal-actions {
		display: flex;
		gap: 0.5rem;
		justify-content: center;
		flex-wrap: wrap;
		margin-top: 0.9rem;
	}
</style>
