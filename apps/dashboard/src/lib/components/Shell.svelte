<script lang="ts">
	import type { Snippet } from 'svelte';
	import { link, location } from 'svelte-spa-router';
	import { user, logout } from '../session';
	import { push } from 'svelte-spa-router';

	interface Props {
		children?: Snippet;
	}
	let { children }: Props = $props();

	interface NavItem {
		href: string;
		label: string;
		icon: string;
	}

	// 6 menu datar — tanpa grup, tanpa submenu (design-direction.md §3).
	const NAV: NavItem[] = [
		{ href: '/', label: 'Beranda', icon: 'M3 11.5 12 3l9 8.5M5 10.5V21h14V10.5' },
		{ href: '/acara', label: 'Acara', icon: 'M5 5h14v16H5zM5 9h14M9 3v4M15 3v4' },
		{ href: '/design', label: 'Design', icon: 'M4 20 20 4M4 4h7v7H4zM13 13h7v7h-7z' },
		{ href: '/tamu', label: 'Tamu', icon: 'M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM2 20c0-3.3 2.7-5 6-5s6 1.7 6 5M16 11a3 3 0 1 0 0-6M17 15c2.4.4 5 1.9 5 5' },
		{ href: '/hadiah', label: 'Hadiah', icon: 'M4 9h16v11H4zM12 9v11M4 13h16M12 9a3 3 0 0 0 0-6 3 3 0 0 0 0 6Z' },
		{ href: '/pengaturan', label: 'Pengaturan', icon: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6ZM19 12a7 7 0 0 0-.1-1.2l2-1.5-2-3.4-2.3 1a7 7 0 0 0-2-1.2L14.2 3h-4l-.4 2.7a7 7 0 0 0-2 1.2l-2.3-1-2 3.4 2 1.5A7 7 0 0 0 5 12c0 .4 0 .8.1 1.2l-2 1.5 2 3.4 2.3-1a7 7 0 0 0 2 1.2l.4 2.7h4l.4-2.7a7 7 0 0 0 2-1.2l2.3 1 2-3.4-2-1.5c.1-.4.1-.8.1-1.2Z' }
	];

	// Menu Admin — di luar 6 menu customer: hanya tampil untuk peran
	// admin/support (permukaan terpisah, bukan menu customer ke-7).
	const ADMIN_NAV: NavItem = {
		href: '/admin',
		label: 'Admin',
		icon: 'M12 3 5 6v5c0 4.5 3 8.2 7 10 4-1.8 7-5.5 7-10V6l-7-3ZM12 8v4M12 15.5v.5'
	};

	// Navigasi efektif: 6 menu customer + Admin bila berhak.
	const navItems = $derived(
		$user && ($user.role === 'admin' || $user.role === 'support')
			? [...NAV, ADMIN_NAV]
			: NAV
	);

	let loggingOut = $state(false);

	function isActive(href: string): boolean {
		if (href === '/') return $location === '/' || $location === '';
		return $location === href || $location.startsWith(href + '/');
	}

	async function handleLogout() {
		loggingOut = true;
		await logout();
		push('/masuk');
	}
</script>

<div class="shell">
	<aside class="sidebar" aria-label="Navigasi utama">
		<a class="brand" href="/" use:link>
			<span class="brand-mark" aria-hidden="true">✦</span>
			<span class="brand-text">
				<strong>Undangan</strong>
				<span>Digital</span>
			</span>
		</a>
		<nav>
			{#each navItems as item (item.href)}
				<a
					href={item.href}
					use:link
					class="nav-item"
					class:active={isActive(item.href)}
					aria-current={isActive(item.href) ? 'page' : undefined}
				>
					<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
						<path d={item.icon} />
					</svg>
					{item.label}
				</a>
			{/each}
		</nav>
		<div class="sidebar-foot">
			{#if $user}
				<p class="who">
					<strong>{$user.display_name}</strong>
					<span class="muted small">{$user.email ?? ''}</span>
				</p>
				<button class="btn btn-ghost btn-sm btn-block" onclick={handleLogout} disabled={loggingOut}>
					{loggingOut ? 'Keluar…' : 'Keluar'}
				</button>
			{/if}
		</div>
	</aside>

	<div class="main">
		<header class="topbar">
			<a class="brand-mobile" href="/" use:link aria-label="Beranda">
				<span aria-hidden="true">✦</span> Undangan Digital
			</a>
			{#if $user}
				<span class="topbar-user">Halo, <strong>{$user.display_name}</strong></span>
			{/if}
		</header>
		<main>
			{@render children?.()}
		</main>
	</div>

	<nav class="bottombar" aria-label="Navigasi utama (seluler)">
		{#each navItems as item (item.href)}
			<a
				href={item.href}
				use:link
				class="bottom-item"
				class:active={isActive(item.href)}
				aria-current={isActive(item.href) ? 'page' : undefined}
				aria-label={item.label}
			>
				<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
					<path d={item.icon} />
				</svg>
				<span>{item.label}</span>
			</a>
		{/each}
	</nav>
</div>

<style>
	.shell {
		min-height: 100svh;
	}
	.sidebar {
		display: none;
	}
	.topbar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.8rem 1rem;
		background: var(--pinus);
		color: #fff;
		position: sticky;
		top: 0;
		z-index: 20;
	}
	.brand-mobile {
		color: #fff;
		text-decoration: none;
		font-family: var(--font-display);
		font-weight: 700;
		font-size: 1.1rem;
		min-height: 44px;
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
	}
	.brand-mobile span[aria-hidden='true'] {
		color: var(--emas);
	}
	.topbar-user {
		font-size: 0.9rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.bottombar {
		position: fixed;
		left: 0;
		right: 0;
		bottom: 0;
		z-index: 20;
		display: grid;
		grid-template-columns: repeat(6, 1fr);
		background: var(--surface);
		border-top: 1px solid var(--border);
		padding-bottom: env(safe-area-inset-bottom);
	}
	.bottom-item {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 2px;
		min-height: 56px;
		padding: 6px 2px 8px;
		color: var(--ink-muted);
		text-decoration: none;
		font-size: 0.68rem;
		font-weight: 600;
	}
	.bottom-item.active {
		color: var(--pinus);
	}
	.bottom-item.active svg {
		color: var(--pinus);
	}

	@media (min-width: 900px) {
		.shell {
			display: flex;
		}
		.topbar,
		.bottombar {
			display: none;
		}
		.sidebar {
			display: flex;
			flex-direction: column;
			width: var(--sidebar-w);
			flex-shrink: 0;
			background: var(--pinus);
			color: #fff;
			min-height: 100svh;
			position: sticky;
			top: 0;
			height: 100svh;
			padding: 1.25rem 1rem;
		}
		.brand {
			display: flex;
			align-items: center;
			gap: 0.6rem;
			color: #fff;
			text-decoration: none;
			padding: 0.25rem 0.5rem 1.25rem;
			border-bottom: 1px solid rgba(255, 255, 255, 0.18);
			margin-bottom: 1rem;
		}
		.brand-mark {
			color: var(--emas);
			font-size: 1.5rem;
			line-height: 1;
		}
		.brand-text {
			display: flex;
			flex-direction: column;
			line-height: 1.15;
			font-family: var(--font-display);
		}
		.brand-text strong {
			font-size: 1.15rem;
		}
		.brand-text span {
			font-size: 0.85rem;
			color: rgba(255, 255, 255, 0.8);
		}
		.sidebar nav {
			display: flex;
			flex-direction: column;
			gap: 0.25rem;
		}
		.nav-item {
			display: flex;
			align-items: center;
			gap: 0.7rem;
			min-height: 48px;
			padding: 0.6rem 0.8rem;
			border-radius: var(--radius-btn);
			color: rgba(255, 255, 255, 0.85);
			text-decoration: none;
			font-weight: 600;
		}
		.nav-item:hover {
			background: rgba(255, 255, 255, 0.08);
			color: #fff;
		}
		.nav-item.active {
			background: rgba(255, 255, 255, 0.14);
			color: #fff;
			box-shadow: inset 3px 0 0 var(--emas);
		}
		.sidebar-foot {
			margin-top: auto;
			border-top: 1px solid rgba(255, 255, 255, 0.18);
			padding-top: 1rem;
		}
		.who {
			margin: 0 0 0.75rem;
			display: flex;
			flex-direction: column;
			line-height: 1.35;
			padding: 0 0.25rem;
		}
		.who span {
			color: rgba(255, 255, 255, 0.7);
			overflow-wrap: anywhere;
		}
		.sidebar-foot .btn-ghost {
			background: transparent;
			border-color: rgba(255, 255, 255, 0.35);
			color: #fff;
		}
		.sidebar-foot .btn-ghost:hover {
			border-color: #fff;
		}
		.main {
			flex: 1;
			min-width: 0;
		}
	}
</style>
