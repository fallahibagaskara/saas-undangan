<!-- Tab Keamanan — status TOTP akun admin ini + nonaktifkan (re-auth password).
     Bila TOTP belum aktif, tab ini menampilkan alur setup yang sama dengan
     gerbang 2FA (TotpGate). Menonaktifkan 2FA mencabut semua sesi lain dan
     menutup route admin sampai setup ulang selesai (perilaku server). -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../api';
	import { loadSession } from '../../session';
	import type { TotpStatus } from '../../types';
	import TotpGate from './TotpGate.svelte';

	interface Props {
		// Dipanggil setelah 2FA berhasil dinonaktifkan — induk menutup panel
		// admin (reset verified) agar klaim "panel tertutup" langsung benar
		// tanpa menunggu reload (QA-ADMUI-03). Pesan sukses diteruskan agar
		// tetap terlihat di atas gerbang setelah tab ini dilepas.
		ondisabled?: (message: string) => void;
	}
	let { ondisabled }: Props = $props();

	let loading = $state(true);
	let error = $state('');
	let status = $state<TotpStatus | null>(null);

	let password = $state('');
	let confirmDisable = $state(false);
	let busy = $state(false);
	let msg = $state('');

	async function load() {
		loading = true;
		error = '';
		try {
			status = await api.totpStatus();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memuat status 2FA.';
		} finally {
			loading = false;
		}
	}

	onMount(load);

	async function disable(e: SubmitEvent) {
		e.preventDefault();
		if (!password) return;
		busy = true;
		error = '';
		msg = '';
		try {
			await api.totpDisable(password);
			const doneMsg = '2FA dinonaktifkan. Semua sesi lain dicabut; Panel Admin tertutup sampai kamu mengaktifkan 2FA lagi.';
			msg = doneMsg;
			password = '';
			confirmDisable = false;
			await load();
			// Sesi ini kehilangan penanda 2FA — muat ulang profil agar guard tahu.
			await loadSession(true);
			// Tutup panel admin di induk (QA-ADMUI-03).
			ondisabled?.(doneMsg);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal menonaktifkan 2FA.';
		} finally {
			busy = false;
		}
	}
</script>

{#if loading}
	<p class="muted" role="status">Memuat status keamanan…</p>
{:else if error && !status}
	<div class="alert alert-error" role="alert">{error}</div>
{:else if status}
	{#if msg}<div class="alert alert-ok" role="alert">{msg}</div>{/if}
	{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}

	<section class="card">
		<h2>Autentikasi dua faktor (TOTP)</h2>
		{#if status.enabled}
			<p>
				Status: <span class="chip chip-green">Aktif</span>
				<span class="muted">· sesi ini {status.verified_this_session ? 'sudah terverifikasi 2FA' : 'belum terverifikasi 2FA'}</span>
			</p>
			<p class="muted">Sisa kode pemulihan: <strong>{status.recovery_codes_left}</strong> (masing-masing sekali pakai).</p>
			{#if confirmDisable}
				<form onsubmit={disable} novalidate>
					<p><strong>Nonaktifkan 2FA?</strong> Semua sesi lain akan dicabut dan Panel Admin tertutup sampai kamu mengaktifkan 2FA lagi.</p>
					<div class="field">
						<label for="totp-disable-password">Password akun (konfirmasi)</label>
						<input
							id="totp-disable-password"
							type="password"
							autocomplete="current-password"
							bind:value={password}
							required
						/>
					</div>
					<button class="btn btn-danger-ghost" type="submit" disabled={busy || !password}>
						{busy ? 'Memproses…' : 'Ya, nonaktifkan 2FA'}
					</button>
					<button class="btn btn-ghost" type="button" onclick={() => (confirmDisable = false)}>Batal</button>
				</form>
			{:else}
				<button class="btn btn-danger-ghost" type="button" onclick={() => (confirmDisable = true)}>
					Nonaktifkan 2FA
				</button>
			{/if}
		{:else}
			<p>2FA belum aktif di akun ini. Panel Admin membutuhkan 2FA — aktifkan dulu di bawah ini.</p>
			<TotpGate onverified={load} />
		{/if}
	</section>
{/if}
