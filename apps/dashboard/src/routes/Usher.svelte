<script lang="ts">
	// Halaman usher/panitia (gelombang 2): masuk dengan slug undangan +
	// PIN acara dari owner, tanpa akun. Sesi terbatas 12 jam hanya bisa
	// check-in QR + melihat kehadiran undangan itu. Token sesi disimpan
	// di sessionStorage (mati saat tab ditutup) agar refresh di pintu
	// masuk tidak memaksa login ulang; bukan localStorage.
	import { onMount } from 'svelte';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';
	import { formatDateTime } from '../lib/format';
	import { querystring } from '../lib/router';
	import type { CheckinItemDTO, CheckinResultDTO, UsherLoginDTO } from '../lib/types';

	const TOKEN_KEY = 'usher-token';

	const params = new URLSearchParams($querystring);
	let slug = $state(params.get('slug') ?? '');
	let pin = $state('');
	let busy = $state(false);
	let error = $state('');

	let token = $state('');
	let session = $state<UsherLoginDTO | null>(null);
	let restoring = $state(true);

	let items = $state<CheckinItemDTO[]>([]);
	let totalGuests = $state(0);
	let checkedInCount = $state(0);

	let scanInput = $state('');
	let scanBusy = $state(false);
	let scanResult = $state<CheckinResultDTO | null>(null);
	let scanError = $state('');

	function clearSession(message = '') {
		token = '';
		session = null;
		items = [];
		sessionStorage.removeItem(TOKEN_KEY);
		if (message) error = message;
	}

	async function refreshAttendance() {
		const c = await api.usherCheckins(token);
		items = c.items ?? [];
		totalGuests = c.total_guests;
		checkedInCount = c.checked_in;
	}

	async function enterSession(tok: string, info: UsherLoginDTO) {
		token = tok;
		session = info;
		sessionStorage.setItem(TOKEN_KEY, tok);
		await refreshAttendance();
	}

	onMount(async () => {
		const saved = sessionStorage.getItem(TOKEN_KEY);
		if (saved) {
			try {
				const info = await api.usherMe(saved);
				await enterSession(saved, info);
			} catch {
				clearSession();
			}
		}
		restoring = false;
	});

	async function login(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!slug.trim() || !pin.trim()) {
			error = 'Isi slug undangan dan PIN dulu, ya.';
			return;
		}
		busy = true;
		try {
			const res = await api.usherLogin(slug.trim(), pin.trim());
			if (!res.token) throw new Error('Server tidak mengembalikan sesi usher.');
			pin = '';
			await enterSession(res.token, res);
		} catch (err) {
			// Server sengaja generik (slug/PIN salah, terkunci, atau PIN
			// belum dibuat semuanya sama) — tampilkan apa adanya.
			error = err instanceof ApiError ? err.message : 'Login usher gagal. Coba lagi.';
		} finally {
			busy = false;
		}
	}

	async function doCheckin(e: SubmitEvent) {
		e.preventDefault();
		if (!scanInput.trim()) return;
		scanBusy = true;
		scanError = '';
		scanResult = null;
		try {
			scanResult = await api.usherCheckin(token, scanInput.trim());
			scanInput = '';
			await refreshAttendance();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				clearSession('Sesi usher berakhir. Masuk lagi dengan PIN acara.');
			} else {
				scanError = err instanceof ApiError ? err.message : 'Check-in gagal.';
			}
		} finally {
			scanBusy = false;
		}
	}

	async function refresh() {
		try {
			await refreshAttendance();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				clearSession('Sesi usher berakhir. Masuk lagi dengan PIN acara.');
			} else {
				scanError = err instanceof ApiError ? err.message : 'Gagal menyegarkan daftar.';
			}
		}
	}

	async function logout() {
		const tok = token;
		clearSession();
		try {
			await api.usherLogout(tok);
		} catch {
			// Sesi lokal sudah dibersihkan; server idempoten.
		}
	}
</script>

{#if restoring}
	<AuthLayout title="Pintu Masuk" subtitle="Memeriksa sesi usher…">
		<p class="muted" role="status">Sebentar…</p>
	</AuthLayout>
{:else if !session}
	<AuthLayout
		title="Pintu Masuk Usher"
		subtitle="Masuk dengan slug undangan dan PIN acara dari pemilik undangan. Tidak perlu akun."
	>
		{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
		<form onsubmit={login} novalidate>
			<div class="field">
				<label for="usher-slug">Slug undangan</label>
				<input
					id="usher-slug"
					type="text"
					autocomplete="off"
					autocapitalize="none"
					placeholder="cth. sela-dimas"
					bind:value={slug}
					required
				/>
				<p class="hint">Bagian akhir tautan undangan, setelah /i/.</p>
			</div>
			<div class="field">
				<label for="usher-pin">PIN acara</label>
				<input
					id="usher-pin"
					type="text"
					autocomplete="off"
					autocapitalize="characters"
					placeholder="cth. ABCD-2345"
					bind:value={pin}
					required
				/>
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Masuk…' : 'Masuk sebagai usher'}
			</button>
		</form>
	</AuthLayout>
{:else}
	<AuthLayout
		title="Check-in Tamu"
		subtitle="{session.title} · {session.slug} — sesi usher sampai {formatDateTime(session.expires_at)}"
	>
		<section aria-label="Kehadiran">
			<div class="usher-head">
				<strong>{checkedInCount} / {totalGuests} sudah check-in</strong>
				<span>
					<button class="btn btn-ghost btn-sm" type="button" onclick={refresh}>Segarkan</button>
					<button class="btn btn-ghost btn-sm" type="button" onclick={logout}>Keluar</button>
				</span>
			</div>
		</section>

		<form onsubmit={doCheckin} style="margin-top: 1rem">
			<div class="field">
				<label for="usher-scan">Token / tautan QR tamu</label>
				<input
					id="usher-scan"
					type="text"
					bind:value={scanInput}
					placeholder="Tempel hasil pindaian QR di sini"
					autocomplete="off"
					required
				/>
				<p class="hint">Pemindai barcode bekerja sebagai keyboard — pindai, lalu Enter.</p>
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={scanBusy || !scanInput.trim()}>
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

		<section aria-label="Daftar kehadiran" style="margin-top: 1.2rem">
			<h3>Sudah hadir ({items.length})</h3>
			{#if items.length === 0}
				<p class="muted small">Belum ada tamu yang check-in.</p>
			{:else}
				<ul class="attendance">
					{#each items as item (item.id)}
						<li>
							<strong>{item.name}</strong>
							<span class="muted small">{formatDateTime(item.checked_in_at)}</span>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	</AuthLayout>
{/if}

<style>
	.usher-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
		flex-wrap: wrap;
	}
	.attendance {
		list-style: none;
		margin: 0;
		padding: 0;
		max-height: 40svh;
		overflow-y: auto;
	}
	.attendance li {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.55rem 0;
		border-bottom: 1px solid var(--border);
	}
	.attendance li:last-child {
		border-bottom: none;
	}
</style>
