<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import ThemePhone from '$lib/components/ThemePhone.svelte';
	import { REGISTER_URL, THEMES, THEME_CATEGORIES } from '$lib/data';

	const readyThemes = THEMES.filter((t) => t.status === 'jadi');
	const comingThemes = THEMES.filter((t) => t.status === 'produksi');

	// Kelompok "dalam produksi" per kategori — tiap kelompok punya heading
	// ber-id sendiri supaya chip kategori (#modern, #moody, ...) selalu
	// mengarah ke elemen yang ada (prerender menolak id yang hilang/duplikat).
	// Moody belum punya tema khusus: diwakili varian gelap Ruang Hening;
	// tema khusus Moody (Larut Malam) adalah prioritas tambahan pertama
	// menurut design-direction §4.3.
	const GROUPS = [
		{ id: 'modern', label: 'Modern', themes: comingThemes.filter((t) => t.category === 'Modern') },
		{ id: 'klasik', label: 'Klasik', themes: comingThemes.filter((t) => t.category === 'Klasik') },
		{ id: 'adat', label: 'Adat', themes: comingThemes.filter((t) => t.category.startsWith('Adat')) },
		{ id: 'floral', label: 'Floral', themes: comingThemes.filter((t) => t.category === 'Floral') },
		{
			id: 'minimal',
			label: 'Minimal',
			themes: comingThemes.filter((t) => t.category.startsWith('Minimal'))
		},
		{
			id: 'moody',
			label: 'Moody',
			themes: [],
			note: 'Diwakili varian gelap Ruang Hening (satu tema, dua token: terang & gelap). Tema khusus Moody — Larut Malam — adalah prioritas tambahan pertama setelah rilis.'
		}
	];
</script>

<Seo
	title="Katalog Tema Undangan Digital — Adat, Modern, Klasik | Undangan Digital"
	description="Katalog tema undangan digital: Siger Emas (adat Sunda) dan Arunika (modern) sudah bisa dipakai. Target 40 tema saat rilis — Sunda, Jawa, Minang, Batak, Bali, Floral, Minimal, dan Moody dalam produksi."
	path="/tema"
/>

<section>
	<div class="wrap">
		<p class="eyebrow">Katalog tema</p>
		<h1>Tema yang benar-benar sudah bisa dipakai</h1>
		<p class="lead">
			Kami hanya menampilkan tema yang sudah jadi. Target kami 40 tema saat rilis (lantai
			25–30) — tema di bawah ini sudah jadi, sisanya masih digambar serius oleh tim.
		</p>

		<div class="chip-row" aria-label="Kategori tema">
			{#each THEME_CATEGORIES as cat}
				<a class="chip" href="#{cat.toLowerCase()}"><span class="dot" aria-hidden="true"></span>{cat}</a>
			{/each}
		</div>

		<div class="grid-2" style="margin-top: 36px;">
			{#each readyThemes as theme}
				<article class="card theme-card">
					<div class="theme-preview" style="background: {theme.tokens?.bg};">
						<ThemePhone {theme} />
					</div>
					<div class="theme-body">
						<span class="badge badge-ready">Sudah bisa dipakai</span>
						{#if theme.category.startsWith('Adat')}
							<span class="badge badge-adat">Adat</span>
						{/if}
						<h2 style="font-size: 25px; margin-top: 12px;">{theme.name}</h2>
						<p class="theme-meta">{theme.category} · Varian {theme.variant}</p>
						<p>{theme.note}</p>
						<div class="swatches" aria-label="Palet warna tema {theme.name}">
							{#if theme.tokens}
								<span class="swatch" style="background: {theme.tokens.bg};" title="Latar"></span>
								<span class="swatch" style="background: {theme.tokens.surface};" title="Permukaan"></span>
								<span class="swatch" style="background: {theme.tokens.text};" title="Teks"></span>
								<span class="swatch" style="background: {theme.tokens.accent};" title="Aksen"></span>
							{/if}
						</div>
						<p style="margin-top: 20px; margin-bottom: 0;">
							<a class="btn btn-primary" href={REGISTER_URL}>Pakai Tema {theme.name}</a>
						</p>
					</div>
				</article>
			{/each}
		</div>

		<h2 style="margin-top: 56px;">Dalam produksi</h2>
		<p class="lead">
			Nama-nama di bawah ini sudah ditetapkan (design-direction §4.3) dan sedang digarap.
			Kami tidak menampilkan gambar untuk tema yang belum jadi.
		</p>
		{#each GROUPS as group}
			<h3 id={group.id} style="margin-top: 36px;">{group.label}</h3>
			{#if group.note}
				<p class="lead">{group.note}</p>
			{/if}
			{#if group.themes.length > 0}
				<ul class="theme-coming">
					{#each group.themes as theme}
						<li>
							<strong>{theme.name}</strong>
							<span>{theme.category} · Varian {theme.variant} — {theme.note}</span>
							<span class="badge badge-soon" style="margin-top: 8px;">Dalam produksi</span>
						</li>
					{/each}
				</ul>
			{/if}
		{/each}
		<p style="margin-top: 28px;">
			Setiap tema adalah satu set token desain + varian layout + ornamen SVG buatan tim.
			Foto prewedding tidak pernah wajib — semua tema tetap utuh dan cantik dengan nol foto.
		</p>
	</div>
</section>
