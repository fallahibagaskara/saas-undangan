<script lang="ts">
	import { onMount } from 'svelte';
	import type { ComponentType } from 'svelte';
	import Router, { location, push } from 'svelte-spa-router';
	import wrap from 'svelte-spa-router/wrap';
	import ShellPage from './lib/components/ShellPage.svelte';
	import { loadSession, sessionState, isAuthed, user } from './lib/session';
	import Login from './routes/Login.svelte';
	import Register from './routes/Register.svelte';
	import ForgotPassword from './routes/ForgotPassword.svelte';
	import ResetPassword from './routes/ResetPassword.svelte';
	import VerifyEmail from './routes/VerifyEmail.svelte';
	import Home from './routes/Home.svelte';
	import Packages from './routes/Packages.svelte';
	import Events from './routes/Events.svelte';
	import Design from './routes/Design.svelte';
	import Editor from './routes/Editor.svelte';
	import Guests from './routes/Guests.svelte';
	import Gifts from './routes/Gifts.svelte';
	import Settings from './routes/Settings.svelte';
	import Admin from './routes/Admin.svelte';
	import NotFound from './routes/NotFound.svelte';

	// Halaman publik (auth) — tidak butuh sesi.
	const AUTH_PAGES = ['/masuk', '/daftar', '/lupa-password', '/reset-password', '/verifikasi-email'];

	// svelte-spa-router v4 mengetikkan component sebagai ComponentType kelas
	// (Svelte 4); komponen Svelte 5 di-cast di sini — runtime-nya didukung
	// (router v4 kompatibel Svelte 5), hanya tipenya yang belum diperbarui.
	const ShellPageComponent = ShellPage as unknown as ComponentType;
	const routes = {
		'/masuk': Login,
		'/daftar': Register,
		'/lupa-password': ForgotPassword,
		'/reset-password': ResetPassword,
		'/verifikasi-email': VerifyEmail,
		'/': wrap({ component: ShellPageComponent, props: { page: Home } }),
		'/paket': wrap({ component: ShellPageComponent, props: { page: Packages } }),
		'/acara': wrap({ component: ShellPageComponent, props: { page: Events } }),
		'/design': wrap({ component: ShellPageComponent, props: { page: Design } }),
		'/design/:id': wrap({ component: ShellPageComponent, props: { page: Editor } }),
		'/tamu': wrap({ component: ShellPageComponent, props: { page: Guests } }),
		'/hadiah': wrap({ component: ShellPageComponent, props: { page: Gifts } }),
		'/pengaturan': wrap({ component: ShellPageComponent, props: { page: Settings } }),
		'/admin': wrap({ component: ShellPageComponent, props: { page: Admin } }),
		'*': wrap({ component: ShellPageComponent, props: { page: NotFound } })
	};

	let ready = $state(false);

	onMount(async () => {
		// Cek sesi via GET /v1/me SEBELUM router dirender — tidak ada kilatan
		// halaman terproteksi untuk tamu.
		await loadSession();
		ready = true;
	});

	// Guard UI: tamu -> /masuk; user login yang membuka halaman auth -> /;
	// customer biasa yang membuka /admin -> / (halaman Admin juga menolak
	// peran customer sendiri). Ini hanya menyembunyikan halaman; penegakan
	// sesungguhnya ada di server (setiap panggilan API memeriksa sesi).
	$effect(() => {
		if (!ready) return;
		const loc = $location;
		const authed = isAuthed();
		if (!authed && !AUTH_PAGES.includes(loc)) {
			push('/masuk');
		} else if (authed && AUTH_PAGES.includes(loc)) {
			push('/');
		} else if (authed && loc === '/admin') {
			const u = $user;
			if (u && u.role !== 'admin' && u.role !== 'support') {
				push('/');
			}
		}
	});
</script>

{#if !ready || $sessionState === 'loading'}
	<div class="boot" role="status">
		<p><span aria-hidden="true">✦</span> Memuat dashboard…</p>
	</div>
{:else}
	<Router {routes} />
{/if}

<style>
	.boot {
		min-height: 100svh;
		display: flex;
		align-items: center;
		justify-content: center;
		color: var(--pinus);
		font-family: var(--font-display);
		font-size: 1.2rem;
	}
	.boot span {
		color: var(--emas);
	}
</style>
