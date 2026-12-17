<script lang="ts">
	import { link, push } from '../lib/router';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';
	import { loadSession } from '../lib/session';

	let email = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!email || !password) {
			error = 'Isi email dan password dulu, ya.';
			return;
		}
		busy = true;
		try {
			await api.login(email.trim(), password);
			await loadSession(true);
			push('/');
		} catch (err) {
			// Server sengaja mengembalikan pesan generik agar tidak membocorkan
			// keberadaan akun — tampilkan apa adanya.
			error = err instanceof ApiError ? err.message : 'Login gagal. Coba lagi.';
		} finally {
			busy = false;
		}
	}
</script>

<AuthLayout title="Selamat datang kembali" subtitle="Masuk ke dashboard undanganmu.">
	{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
	<form onsubmit={submit} novalidate>
		<div class="field">
			<label for="login-email">Email</label>
			<input
				id="login-email"
				type="email"
				autocomplete="email"
				placeholder="kamu@contoh.id"
				bind:value={email}
				required
			/>
		</div>
		<div class="field">
			<label for="login-password">Password</label>
			<input
				id="login-password"
				type="password"
				autocomplete="current-password"
				placeholder="Password kamu"
				bind:value={password}
				required
			/>
		</div>
		<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
			{busy ? 'Masuk…' : 'Masuk'}
		</button>
	</form>
	<p class="auth-links">
		<a href="/masuk-otp" use:link>Masuk dengan OTP WhatsApp</a>
		<span aria-hidden="true">·</span>
		<a href="/lupa-password" use:link>Lupa password?</a>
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
</style>
