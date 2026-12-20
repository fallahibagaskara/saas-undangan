<script lang="ts">
	import { onMount } from 'svelte';
	import Router from './lib/Router.svelte';
	import { location, push, wrap } from './lib/router';
	import ShellPage from './lib/components/ShellPage.svelte';
	import { loadSession, sessionState, isAuthed, user } from './lib/session';
	import Login from './routes/Login.svelte';
	import LoginOtp from './routes/LoginOtp.svelte';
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
	import Usher from './routes/Usher.svelte';

	// Halaman publik (auth) — tidak butuh sesi.
	const AUTH_PAGES = ['/masuk', '/masuk-otp', '/daftar', '/lupa-password', '/reset-password', '/verifikasi-email'];
	// Halaman usher juga publik (login slug+PIN, tanpa akun owner), tapi
	// owner yang sedang login TIDAK dialihkan darinya — ia boleh membuka
	// /usher untuk menguji PIN acaranya sendiri.
	const PUBLIC_PAGES = [...AUTH_PAGES, '/usher'];

	// Router History API internal (lib/router.ts + lib/Router.svelte) —
	// URL bersih tanpa '#'. Halaman terproteksi dibungkus ShellPage; guard
	// sesi di efek lokasi di bawah.
	const routes = {
		'/masuk': Login,
		'/masuk-otp': LoginOtp,
		'/daftar': Register,
		'/lupa-password': ForgotPassword,
		'/reset-password': ResetPassword,
		'/verifikasi-email': VerifyEmail,
		'/usher': Usher,
		'/': wrap({ component: ShellPage, props: { page: Home } }),
		'/paket': wrap({ component: ShellPage, props: { page: Packages } }),
		'/acara': wrap({ component: ShellPage, props: { page: Events } }),
		'/design': wrap({ component: ShellPage, props: { page: Design } }),
		'/design/:id': wrap({ component: ShellPage, props: { page: Editor } }),
		'/tamu': wrap({ component: ShellPage, props: { page: Guests } }),
		'/hadiah': wrap({ component: ShellPage, props: { page: Gifts } }),
		'/pengaturan': wrap({ component: ShellPage, props: { page: Settings } }),
		'/admin': wrap({ component: ShellPage, props: { page: Admin } }),
		'*': wrap({ component: ShellPage, props: { page: NotFound } })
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
		if (!authed && !PUBLIC_PAGES.includes(loc)) {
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
