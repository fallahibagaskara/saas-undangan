<script lang="ts">
	import { link, push } from 'svelte-spa-router';
	import { api, ApiError } from '../lib/api';
	import { user, logout } from '../lib/session';

	let currentPassword = $state('');
	let newPassword = $state('');
	let confirm = $state('');
	let pwError = $state('');
	let pwOk = $state(false);
	let pwBusy = $state(false);
	let loggingOut = $state(false);

	async function changePassword(e: SubmitEvent) {
		e.preventDefault();
		pwError = '';
		pwOk = false;
		if (newPassword.length < 10) {
			pwError = 'Password baru minimal 10 karakter.';
			return;
		}
		if (newPassword !== confirm) {
			pwError = 'Konfirmasi password tidak sama.';
			return;
		}
		pwBusy = true;
		try {
			await api.changePassword(currentPassword, newPassword);
			pwOk = true;
			currentPassword = '';
			newPassword = '';
			confirm = '';
		} catch (err) {
			pwError =
				err instanceof ApiError ? err.message : 'Ganti password gagal. Coba lagi.';
		} finally {
			pwBusy = false;
		}
	}

	async function handleLogout() {
		loggingOut = true;
		await logout();
		push('/masuk');
	}
</script>

<div class="page">
	<div class="page-head">
		<h1>Pengaturan</h1>
		<p>Profil, keamanan akun, dan pembayaranmu.</p>
	</div>

	<section class="card" aria-label="Profil">
		<h2>Profil</h2>
		{#if $user}
			<dl class="profile">
				<div><dt>Nama tampilan</dt><dd>{$user.display_name}</dd></div>
				<div><dt>Email</dt><dd>{$user.email ?? '—'}</dd></div>
				<div><dt>Nomor WhatsApp</dt><dd>{$user.phone ?? '—'}</dd></div>
				<div><dt>Peran</dt><dd>{$user.role}</dd></div>
			</dl>
		{:else}
			<p class="muted">Memuat profil…</p>
		{/if}
	</section>

	<section class="card" aria-label="Pembayaran">
		<h2>Pembayaran</h2>
		<p class="muted">
			Lihat paket, buat pesanan baru, dan pantau status pembayaran (Duitku) di halaman
			Paket & Pesanan.
		</p>
		<a class="btn btn-ghost" href="/paket" use:link>Ke Paket & Pesanan</a>
	</section>

	<section class="card" aria-label="Ganti password">
		<h2>Ganti password</h2>
		{#if pwOk}
			<div class="alert alert-ok" role="status">
				Password diganti. Semua sesi lain sudah dicabut.
			</div>
		{/if}
		{#if pwError}<div class="alert alert-error" role="alert">{pwError}</div>{/if}
		<form onsubmit={changePassword} novalidate>
			<div class="field">
				<label for="set-current">Password saat ini</label>
				<input
					id="set-current"
					type="password"
					autocomplete="current-password"
					bind:value={currentPassword}
					required
				/>
			</div>
			<div class="field">
				<label for="set-new">Password baru</label>
				<input
					id="set-new"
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
				<label for="set-confirm">Ulangi password baru</label>
				<input
					id="set-confirm"
					type="password"
					autocomplete="new-password"
					bind:value={confirm}
					required
				/>
				{#if confirm && confirm !== newPassword}
					<p class="error">Konfirmasi password tidak sama.</p>
				{/if}
			</div>
			<button class="btn btn-primary" type="submit" disabled={pwBusy}>
				{pwBusy ? 'Menyimpan…' : 'Simpan password baru'}
			</button>
		</form>
	</section>

	<section class="card" aria-label="Keluar">
		<h2>Keluar</h2>
		<p class="muted">Akhiri sesi di perangkat ini.</p>
		<button class="btn btn-danger-ghost" onclick={handleLogout} disabled={loggingOut}>
			{loggingOut ? 'Keluar…' : 'Keluar dari dashboard'}
		</button>
	</section>
</div>

<style>
	.profile {
		margin: 0;
		display: grid;
		gap: 0.6rem;
	}
	.profile div {
		display: grid;
		grid-template-columns: 160px 1fr;
		gap: 0.5rem;
	}
	.profile dt {
		font-weight: 700;
		color: var(--ink-muted);
		font-size: 0.92rem;
	}
	.profile dd {
		margin: 0;
		overflow-wrap: anywhere;
	}
	@media (max-width: 640px) {
		.profile div {
			grid-template-columns: 1fr;
			gap: 0;
		}
	}
</style>
