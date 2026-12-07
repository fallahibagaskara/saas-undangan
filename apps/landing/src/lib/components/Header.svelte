<script lang="ts">
	import { LOGIN_URL, REGISTER_URL } from '$lib/data';

	const NAV = [
		{ href: '/tema', label: 'Tema' },
		{ href: '/fitur', label: 'Fitur' },
		{ href: '/harga', label: 'Harga' },
		{ href: '/faq', label: 'FAQ' },
		{ href: '/tentang', label: 'Tentang' }
	];
</script>

<header class="site-header">
	<div class="wrap">
		<a class="brand" href="/" aria-label="Beranda Undangan Digital">
			<span class="brand-mark" aria-hidden="true">✦</span>
			<span>Undangan Digital</span>
		</a>
		<nav class="main-nav" aria-label="Navigasi utama">
			{#each NAV as item}
				<a href={item.href}>{item.label}</a>
			{/each}
		</nav>
		<div class="header-cta">
			<a class="btn btn-ghost" href={LOGIN_URL}>Masuk</a>
			<a class="btn btn-primary" href={REGISTER_URL}>Buat Undangan</a>
		</div>
		<!-- Menu HP tanpa JS: checkbox hack (lihat app.css). -->
		<label class="nav-toggle" for="nav-check" aria-label="Buka menu">☰</label>
	</div>
	<input type="checkbox" id="nav-check" aria-hidden="true" tabindex="-1" />
	<nav class="mobile-nav" aria-label="Navigasi utama (ponsel)">
		{#each NAV as item}
			<a href={item.href}>{item.label}</a>
		{/each}
		<a href={LOGIN_URL}>Masuk</a>
		<a href={REGISTER_URL}>Buat Undangan</a>
	</nav>
</header>
