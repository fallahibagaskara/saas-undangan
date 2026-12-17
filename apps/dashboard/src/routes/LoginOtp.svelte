<script lang="ts">
	// Masuk/daftar via OTP WhatsApp (PRD-v2 §5.2: persona utama hidup
	// di WhatsApp). Permintaan kode dilindungi Turnstile (backlog B-2,
	// action "otp_request") — token sekali pakai, widget di-reset
	// setelah setiap permintaan termasuk kirim ulang.
	import { link, push } from '../lib/router';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import TurnstileWidget from '../lib/components/TurnstileWidget.svelte';
	import { api, ApiError } from '../lib/api';
	import { loadSession } from '../lib/session';
	import { turnstileEnabled } from '../lib/turnstile';

	let phoneInput = $state('');
	let code = $state('');
	let step = $state<'phone' | 'code'>('phone');
	let error = $state('');
	let notice = $state('');
	let busy = $state(false);
	let turnstileToken = $state('');
	let turnstileWidget: TurnstileWidget | undefined = $state();
	let resendIn = $state(0);
	let resendTimer: ReturnType<typeof setInterval> | undefined;

	// Normalisasi nomor Indonesia ke E.164: 08xx -> +628xx.
	function normalizePhone(raw: string): string {
		const digits = raw.replace(/[\s\-().]/g, '');
		if (digits.startsWith('+')) return digits;
		if (digits.startsWith('62')) return '+' + digits;
		if (digits.startsWith('0')) return '+62' + digits.slice(1);
		return digits;
	}

	function startResendCooldown() {
		resendIn = 60;
		clearInterval(resendTimer);
		resendTimer = setInterval(() => {
			resendIn -= 1;
			if (resendIn <= 0) clearInterval(resendTimer);
		}, 1000);
	}

	async function requestCode(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		notice = '';
		const phone = normalizePhone(phoneInput);
		if (!/^\+[0-9]{9,15}$/.test(phone)) {
			error = 'Nomor WhatsApp tidak valid. Contoh: 0812 3456 7890.';
			return;
		}
		if (turnstileEnabled && !turnstileToken) {
			error = 'Selesaikan pemeriksaan keamanan dulu, ya.';
			return;
		}
		busy = true;
		try {
			await api.requestOtp(phone, 'login', turnstileToken);
			step = 'code';
			notice = `Kode 6 digit dikirim ke WhatsApp ${phone}. Berlaku 5 menit.`;
			startResendCooldown();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal mengirim kode. Coba lagi.';
		} finally {
			busy = false;
			turnstileWidget?.reset();
		}
	}

	async function verify(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!/^[0-9]{6}$/.test(code.trim())) {
			error = 'Kode OTP harus 6 digit angka.';
			return;
		}
		busy = true;
		try {
			await api.verifyOtp(normalizePhone(phoneInput), 'login', code.trim());
			await loadSession(true);
			push('/');
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Verifikasi gagal. Coba lagi.';
		} finally {
			busy = false;
		}
	}
</script>

<AuthLayout title="Masuk dengan WhatsApp" subtitle="Tanpa password — kami kirim kode OTP ke nomor WhatsApp kamu. Nomor baru otomatis terdaftar.">
	{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
	{#if notice}<div class="alert" role="status">{notice}</div>{/if}

	{#if step === 'phone'}
		<form onsubmit={requestCode} novalidate>
			<div class="field">
				<label for="otp-phone">Nomor WhatsApp</label>
				<input
					id="otp-phone"
					type="tel"
					autocomplete="tel"
					inputmode="tel"
					placeholder="cth. 0812 3456 7890"
					bind:value={phoneInput}
					required
				/>
			</div>
			<TurnstileWidget action="otp_request" bind:token={turnstileToken} bind:this={turnstileWidget} />
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Mengirim kode…' : 'Kirim kode OTP'}
			</button>
		</form>
	{:else}
		<form onsubmit={verify} novalidate>
			<div class="field">
				<label for="otp-code">Kode OTP</label>
				<input
					id="otp-code"
					type="text"
					autocomplete="one-time-code"
					inputmode="numeric"
					placeholder="6 digit kode"
					maxlength={6}
					bind:value={code}
					required
				/>
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Memeriksa…' : 'Masuk'}
			</button>
		</form>
		<form onsubmit={requestCode} novalidate class="resend">
			<TurnstileWidget action="otp_request" bind:token={turnstileToken} bind:this={turnstileWidget} />
			<button class="btn btn-block" type="submit" disabled={busy || resendIn > 0}>
				{resendIn > 0 ? `Kirim ulang kode (${resendIn} dtk)` : 'Kirim ulang kode'}
			</button>
			<button
				class="btn btn-block"
				type="button"
				onclick={() => {
					step = 'phone';
					code = '';
					notice = '';
				}}
			>
				Ganti nomor
			</button>
		</form>
	{/if}

	<p class="auth-links">
		<a href="/masuk" use:link>Masuk dengan email</a>
		<span aria-hidden="true">·</span>
		<a href="/daftar" use:link>Belum punya akun? Daftar</a>
	</p>
</AuthLayout>

<style>
	.auth-links {
		margin: 1.1rem 0 0;
		text-align: center;
		font-size: 0.92rem;
	}
	.auth-links a {
		font-weight: 600;
	}
	.resend {
		margin-top: 1rem;
		display: grid;
		gap: 0.6rem;
	}
</style>
