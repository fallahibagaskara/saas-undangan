<script lang="ts">
	import { link, push, querystring } from 'svelte-spa-router';
	import AuthLayout from '../lib/components/AuthLayout.svelte';
	import { api, ApiError } from '../lib/api';

	const params = new URLSearchParams($querystring);
	let token = $state(params.get('token') ?? '');
	let newPassword = $state('');
	let confirm = $state('');
	let error = $state('');
	let done = $state(false);
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!token) {
			error = 'Tautan reset tidak lengkap (token hilang). Minta tautan baru.';
			return;
		}
		if (newPassword.length < 10) {
			error = 'Password baru minimal 10 karakter.';
			return;
		}
		if (newPassword !== confirm) {
			error = 'Konfirmasi password tidak sama.';
			return;
		}
		busy = true;
		try {
			await api.confirmPasswordReset(token, newPassword);
			done = true;
		} catch (err) {
			error =
				err instanceof ApiError
					? err.message
					: 'Reset gagal. Tautan mungkin kedaluwarsa — minta yang baru.';
		} finally {
			busy = false;
		}
	}
</script>

<AuthLayout title="Atur password baru" subtitle="Semua sesi lain akan dicabut demi keamanan.">
	{#if done}
		<div class="alert alert-ok" role="status">
			Password berhasil diganti. Semua sesi lain sudah dicabut — silakan masuk dengan
			password baru.
		</div>
		<button class="btn btn-primary btn-block" onclick={() => push('/masuk')}>
			Masuk sekarang
		</button>
	{:else}
		{#if error}<div class="alert alert-error" role="alert">{error}</div>{/if}
		<form onsubmit={submit} novalidate>
			{#if !params.get('token')}
				<div class="field">
					<label for="rp-token">Token reset (dari tautan email)</label>
					<input id="rp-token" type="text" bind:value={token} required autocomplete="off" />
				</div>
			{/if}
			<div class="field">
				<label for="rp-new">Password baru</label>
				<input
					id="rp-new"
					type="password"
					autocomplete="new-password"
					placeholder="Minimal 10 karakter"
					bind:value={newPassword}
					minlength={10}
					maxlength={128}
					required
				/>
			</div>
			<div class="field">
				<label for="rp-confirm">Ulangi password baru</label>
				<input
					id="rp-confirm"
					type="password"
					autocomplete="new-password"
					bind:value={confirm}
					required
				/>
				{#if confirm && confirm !== newPassword}
					<p class="error">Konfirmasi password tidak sama.</p>
				{/if}
			</div>
			<button class="btn btn-primary btn-block" type="submit" disabled={busy}>
				{busy ? 'Menyimpan…' : 'Simpan password baru'}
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
