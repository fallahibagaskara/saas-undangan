<!-- Gerbang 2FA untuk Panel Admin — route /v1/admin/* menolak sesi yang
     belum menyelesaikan TOTP (403), jadi halaman ini menyelesaikan langkah
     kedua dulu sebelum memuat data admin apa pun.
     Alur server (internal/auth/totp.go):
     - TOTP belum aktif  -> POST /v1/auth/totp/setup (secret + otpauth_url)
       -> POST /v1/auth/totp/verify-setup {code} -> kode pemulihan (sekali).
     - TOTP aktif tapi sesi belum terverifikasi -> POST /v1/auth/totp/verify
       {code TOTP 6 digit | kode pemulihan}.
     Secret tidak pernah disimpan di klien; QR hanya dirender dari otpauth_url
     yang dikembalikan server untuk setup ini. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import QRCode from 'qrcode';
	import { api, ApiError } from '../../api';
	import type { TotpStatus } from '../../types';

	interface Props {
		onverified: () => void;
	}
	let { onverified }: Props = $props();

	let loading = $state(true);
	let error = $state('');
	let status = $state<TotpStatus | null>(null);

	// Setup (TOTP belum aktif)
	let setupSecret = $state('');
	let setupOtpauthUrl = $state('');
	let setupQr = $state('');
	let qrError = $state('');
	let setupCode = $state('');
	let recoveryCodes = $state<string[]>([]);
	let recoveryNotice = $state('');
	let savedRecovery = $state(false);

	// Verifikasi langkah kedua (TOTP aktif, sesi belum terverifikasi)
	let verifyCode = $state('');

	let busy = $state(false);

	onMount(async () => {
		try {
			status = await api.totpStatus();
			if (status.verified_this_session) {
				onverified();
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memeriksa status 2FA.';
		} finally {
			loading = false;
		}
	});

	async function startSetup() {
		error = '';
		qrError = '';
		busy = true;
		try {
			const out = await api.totpSetup();
			// Secret disimpan dulu — QR hanya pelengkap. Bila render QR gagal
			// (mis. tanpa canvas), setup tetap bisa lanjut dengan secret
			// + otpauth URL manual (QA-ADMUI-01).
			setupSecret = out.secret;
			setupOtpauthUrl = out.otpauth_url;
			try {
				setupQr = await QRCode.toDataURL(out.otpauth_url, { width: 220, margin: 1 });
			} catch {
				setupQr = '';
				qrError = 'Kode QR tidak bisa dirender di perangkat ini — masukkan secret di bawah secara manual ke aplikasi authenticator.';
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal memulai setup 2FA.';
		} finally {
			busy = false;
		}
	}

	async function confirmSetup(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			const out = await api.totpVerifySetup(setupCode.trim());
			recoveryCodes = out.recovery_codes;
			recoveryNotice = out.recovery_notice;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Kode salah. Coba lagi.';
		} finally {
			busy = false;
		}
	}

	async function submitVerify(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			await api.totpVerify(verifyCode.trim());
			onverified();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Kode salah. Coba lagi.';
		} finally {
			busy = false;
		}
	}

	async function copyText(text: string) {
		try {
			await navigator.clipboard.writeText(text);
		} catch {
			// Clipboard tidak tersedia — pengguna bisa menyalin manual.
		}
	}
</script>

{#if loading}
	<p class="muted" role="status">Memeriksa status 2FA…</p>
{:else if error && !status}
	<div class="alert alert-error" role="alert">{error}</div>
{:else if status && !status.enabled}
	<!-- TOTP belum aktif: setup dulu. -->
	<section class="card">
		<h2>Aktifkan 2FA (TOTP)</h2>
		<p class="muted">
			Panel Admin hanya bisa dibuka setelah autentikasi dua faktor aktif. Pindai kode QR
			dengan aplikasi authenticator (mis. Google Authenticator, Authy), lalu masukkan kode
			6 digit yang tampil.
		</p>
		{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
		{#if recoveryCodes.length > 0}
			<div class="alert alert-ok" role="alert">
				<strong>2FA aktif.</strong> {recoveryNotice}
			</div>
			<div class="field">
				<p class="field-label">Kode pemulihan — simpan di tempat aman</p>
				<ul class="recovery">
					{#each recoveryCodes as code (code)}
						<li><code>{code}</code></li>
					{/each}
				</ul>
				<button class="btn btn-ghost btn-sm" type="button" onclick={() => copyText(recoveryCodes.join('\n'))}>
					Salin semua kode
				</button>
			</div>
			<label class="check">
				<input type="checkbox" bind:checked={savedRecovery} />
				Saya sudah menyimpan kode pemulihan di tempat aman
			</label>
			<button class="btn btn-primary btn-block" type="button" disabled={!savedRecovery} onclick={onverified}>
				Lanjut ke Panel Admin
			</button>
		{:else if setupSecret}
			{#if setupQr}
				<div class="qr-wrap">
					<img src={setupQr} alt="Kode QR setup TOTP — pindai dengan aplikasi authenticator" width="220" height="220" />
				</div>
			{:else if qrError}
				<div class="alert alert-info" role="alert">{qrError}</div>
				<div class="field">
					<label for="totp-otpauth">Tautan otpauth (tempel ke aplikasi authenticator)</label>
					<div class="secret-row">
						<code class="secret">{setupOtpauthUrl}</code>
						<button class="btn btn-ghost btn-sm" type="button" onclick={() => copyText(setupOtpauthUrl)}>Salin</button>
					</div>
				</div>
			{/if}
			<div class="field">
				<label for="totp-secret">Secret (bila tidak bisa memindai)</label>
				<div class="secret-row">
					<code class="secret">{setupSecret}</code>
					<button class="btn btn-ghost btn-sm" type="button" onclick={() => copyText(setupSecret)}>Salin</button>
				</div>
			</div>
			<form onsubmit={confirmSetup} novalidate>
				<div class="field">
					<label for="totp-setup-code">Kode 6 digit dari aplikasi authenticator</label>
					<input
						id="totp-setup-code"
						inputmode="numeric"
						autocomplete="one-time-code"
						placeholder="123456"
						maxlength="6"
						bind:value={setupCode}
						required
					/>
				</div>
				<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
					{busy ? 'Memverifikasi…' : 'Aktifkan 2FA'}
				</button>
			</form>
		{:else}
			<button class="btn btn-primary" type="button" onclick={startSetup} disabled={busy}>
				{busy ? 'Menyiapkan…' : 'Mulai setup 2FA'}
			</button>
		{/if}
	</section>
{:else if status && status.enabled && !status.verified_this_session}
	<!-- TOTP aktif, sesi ini belum terverifikasi: langkah kedua login. -->
	<section class="card">
		<h2>Verifikasi 2FA</h2>
		<p class="muted">
			Masukkan kode 6 digit dari aplikasi authenticator. Bila authenticator tidak tersedia,
			masukkan salah satu kode pemulihan (masing-masing hanya bisa dipakai sekali).
		</p>
		{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
		<form onsubmit={submitVerify} novalidate>
			<div class="field">
				<label for="totp-code">Kode TOTP / kode pemulihan</label>
				<input
					id="totp-code"
					inputmode="text"
					autocomplete="one-time-code"
					placeholder="123456 atau XXXX-XXXX"
					bind:value={verifyCode}
					required
				/>
				<p class="hint">Sisa kode pemulihan: {status.recovery_codes_left}.</p>
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Memverifikasi…' : 'Verifikasi & buka Panel Admin'}
			</button>
		</form>
	</section>
{/if}

<style>
	.field-label {
		font-weight: 600;
		margin: 0 0 0.35rem;
	}
	.qr-wrap {
		display: flex;
		justify-content: center;
		margin: 1rem 0;
	}
	.qr-wrap img {
		border: 1.5px solid var(--border);
		border-radius: var(--radius-card);
		background: #fff;
	}
	.secret-row {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
	}
	.secret {
		word-break: break-all;
		background: var(--krem-soft);
		padding: 0.5rem 0.65rem;
		border-radius: var(--radius-btn);
		font-size: 0.92rem;
	}
	.recovery {
		list-style: none;
		margin: 0.5rem 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
		gap: 0.4rem;
	}
	.recovery li code {
		display: block;
		text-align: center;
		background: var(--krem-soft);
		padding: 0.5rem;
		border-radius: var(--radius-btn);
		font-size: 0.95rem;
	}
	.check {
		display: flex;
		gap: 0.5rem;
		align-items: flex-start;
		margin: 0.9rem 0;
		font-weight: 600;
	}
	.check input {
		min-width: 20px;
		min-height: 20px;
		margin-top: 2px;
	}
</style>
