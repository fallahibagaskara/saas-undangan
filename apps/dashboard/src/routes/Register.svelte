<script lang="ts">
	import { link, push } from '../lib/router';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';
	import TurnstileWidget from '../lib/components/TurnstileWidget.svelte';
	import { turnstileEnabled } from '../lib/turnstile';

	let displayName = $state('');
	let email = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);
	let turnstileToken = $state('');
	let turnstileWidget: TurnstileWidget | undefined = $state();

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (password.length < 10) {
			error = 'Password minimal 10 karakter.';
			return;
		}
		if (turnstileEnabled && !turnstileToken) {
			error = 'Selesaikan pemeriksaan keamanan dulu, ya.';
			return;
		}
		busy = true;
		try {
			await api.register(email.trim(), password, displayName.trim(), turnstileToken);
			push(`/verifikasi-email?email=${encodeURIComponent(email.trim())}`);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Pendaftaran gagal. Coba lagi.';
		} finally {
			busy = false;
			// Token sekali pakai: reset widget untuk percobaan berikutnya.
			turnstileWidget?.reset();
		}
	}
</script>

<AuthLayout title="Buat akunmu" subtitle="Gratis — bayar nanti saat memilih paket.">
	{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
	<form onsubmit={submit} novalidate>
		<div class="field">
			<label for="reg-name">Nama tampilan</label>
			<input
				id="reg-name"
				type="text"
				autocomplete="name"
				placeholder="cth. Sela & Dimas"
				bind:value={displayName}
				maxlength={100}
				required
			/>
			<p class="hint">Nama ini tampil sebagai sapaan di dashboard.</p>
		</div>
		<div class="field">
			<label for="reg-email">Email</label>
			<input
				id="reg-email"
				type="email"
				autocomplete="email"
				placeholder="kamu@contoh.id"
				bind:value={email}
				required
			/>
		</div>
		<div class="field">
			<label for="reg-password">Password</label>
			<input
				id="reg-password"
				type="password"
				autocomplete="new-password"
				placeholder="Minimal 10 karakter"
				bind:value={password}
				minlength={10}
				maxlength={128}
				required
				aria-invalid={password.length > 0 && password.length < 10}
			/>
			<p class="hint">
				Minimal 10 karakter. Hindari password umum atau yang memuat email/nama kamu —
				server menolaknya demi keamanan akunmu.
			</p>
			{#if password.length > 0 && password.length < 10}
				<p class="error">Password masih {password.length}/10 karakter.</p>
			{/if}
		</div>
		<TurnstileWidget action="register" bind:token={turnstileToken} bind:this={turnstileWidget} />
		<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
			{busy ? 'Mendaftar…' : 'Daftar'}
		</button>
	</form>
	<p class="auth-links">
		Sudah punya akun? <a href="/masuk" use:link>Masuk</a>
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
