<script lang="ts">
	import { link } from 'svelte-spa-router';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';

	let email = $state('');
	let sent = $state(false);
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			// Respons server selalu generik (anti enumerasi akun) — pesan sukses
			// ditampilkan apa pun hasilnya.
			await api.requestPasswordReset(email.trim());
			sent = true;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Gagal mengirim. Coba lagi.';
		} finally {
			busy = false;
		}
	}
</script>

<AuthLayout title="Lupa password" subtitle="Kami kirim tautan reset ke emailmu.">
	{#if sent}
		<div class="alert alert-ok" role="status">
			Bila email itu terdaftar, tautan reset password sudah dikirim. Periksa kotak
			masuk (dan folder spam) — tautan berlaku 1 jam.
		</div>
		<p><a href="/masuk" use:link>← Kembali masuk</a></p>
	{:else}
		{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
		<form onsubmit={submit} novalidate>
			<div class="field">
				<label for="fp-email">Email akunmu</label>
				<input
					id="fp-email"
					type="email"
					autocomplete="email"
					placeholder="kamu@contoh.id"
					bind:value={email}
					required
				/>
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Mengirim…' : 'Kirim tautan reset'}
			</button>
		</form>
		<p class="auth-links"><a href="/masuk" use:link>← Kembali masuk</a></p>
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
