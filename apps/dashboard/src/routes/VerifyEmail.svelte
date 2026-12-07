<script lang="ts">
	import { link, push, querystring } from 'svelte-spa-router';
	import { onMount } from 'svelte';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';

	const params = new URLSearchParams($querystring);
	const emailFromQuery = params.get('email') ?? '';
	const tokenFromQuery = params.get('token') ?? '';

	let email = $state(emailFromQuery);
	let status = $state<'idle' | 'verifying' | 'ok' | 'error'>(tokenFromQuery ? 'verifying' : 'idle');
	let message = $state('');
	let resendBusy = $state(false);
	let resendDone = $state(false);

	onMount(async () => {
		if (!tokenFromQuery) return;
		try {
			await api.verifyEmail(tokenFromQuery);
			status = 'ok';
		} catch (err) {
			status = 'error';
			message =
				err instanceof ApiError
					? err.message
					: 'Verifikasi gagal. Tautan mungkin kedaluwarsa.';
		}
	});

	async function resend(e: SubmitEvent) {
		e.preventDefault();
		resendBusy = true;
		try {
			await api.resendVerification(email.trim());
			resendDone = true;
		} catch {
			// Respons selalu generik dari server — tampilkan sukses yang sama
			// agar tidak membocorkan status akun.
			resendDone = true;
		} finally {
			resendBusy = false;
		}
	}
</script>

<AuthLayout title="Verifikasi email" subtitle="Satu langkah lagi sebelum undanganmu siap dirakit.">
	{#if status === 'verifying'}
		<div class="alert alert-info" role="status">Memverifikasi emailmu…</div>
	{:else if status === 'ok'}
		<div class="alert alert-ok" role="status">
			Email terverifikasi. Selamat datang — silakan masuk ke dashboard.
		</div>
		<button class="btn btn-primary btn-block" onclick={() => push('/masuk')}>
			Masuk ke dashboard
		</button>
	{:else if status === 'error'}
		<div class="alert alert-error" role="alert">{message}</div>
	{:else}
		<div class="alert alert-info" role="status">
			Kami mengirim tautan verifikasi ke <strong>{email || 'emailmu'}</strong>. Klik
			tautan itu (berlaku 24 jam). Belum terima? Periksa folder spam, atau kirim ulang
			di bawah.
		</div>
	{/if}

	{#if status === 'idle' || status === 'error'}
		{#if resendDone}
			<div class="alert alert-ok" role="status">
				Bila email itu terdaftar dan belum terverifikasi, tautan baru sudah dikirim.
			</div>
		{/if}
		<form onsubmit={resend} novalidate>
			<div class="field">
				<label for="ve-email">Email</label>
				<input id="ve-email" type="email" bind:value={email} required />
			</div>
			<button class="btn btn-ghost btn-block" type="submit" disabled={resendBusy}>
				{resendBusy ? 'Mengirim…' : 'Kirim ulang tautan verifikasi'}
			</button>
		</form>
		<p class="auth-links"><a href="/masuk" use:link>Masuk</a></p>
	{/if}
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
</style>
