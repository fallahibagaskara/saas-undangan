<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import ThemePhone from '$lib/components/ThemePhone.svelte';
	import { REGISTER_URL, THEMES, THEME_CATEGORIES } from '$lib/data';

	const readyThemes = THEMES.filter((t) => t.status === 'jadi');

	// Semua tema dikelompokkan per kategori tampil; tiap kelompok punya
	// heading ber-id sendiri supaya chip kategori (#adat, #floral, ...)
	// selalu mengarah ke elemen yang ada (prerender menolak id hilang).
	const GROUPS = [
		{ id: 'adat', label: 'Adat', themes: readyThemes.filter((t) => t.category.startsWith('Adat')) },
		{ id: 'floral', label: 'Floral', themes: readyThemes.filter((t) => t.category === 'Floral') },
		{ id: 'modern', label: 'Modern', themes: readyThemes.filter((t) => t.category === 'Modern') },
		{ id: 'klasik', label: 'Klasik', themes: readyThemes.filter((t) => t.category === 'Klasik') },
		{ id: 'spiritual', label: 'Spiritual', themes: readyThemes.filter((t) => t.category === 'Spiritual') },
		{ id: 'minimal', label: 'Minimal', themes: readyThemes.filter((t) => t.category.startsWith('Minimal')) },
		{ id: 'moody', label: 'Moody', themes: readyThemes.filter((t) => t.category === 'Moody') },
		{ id: 'retro', label: 'Retro', themes: readyThemes.filter((t) => t.category === 'Retro') },
		{ id: 'seasonal', label: 'Seasonal', themes: readyThemes.filter((t) => t.category === 'Seasonal') },
		{ id: 'brush', label: 'Brush', themes: readyThemes.filter((t) => t.category === 'Brush') }
	];
</script>

<Seo
	title="Katalog Tema Undangan Digital — Adat, Modern, Klasik | Undangan Digital"
	description="Katalog tema undangan digital: 40 tema sudah bisa dipakai — adat Sunda, Jawa, Minang, Batak, Bali, Floral, Klasik, Modern, Spiritual, Minimal, Moody, Retro, Seasonal, dan Brush."
	path="/tema"
/>

<section>
	<div class="wrap">
		<p class="eyebrow">Katalog tema</p>
		<h1>40 tema, semuanya sudah bisa dipakai</h1>
		<p class="lead">
			Kami hanya menampilkan tema yang sudah jadi — dan sekarang katalog rilis kami lengkap:
			40 tema aktif di dashboard, masing-masing dengan palet, font, varian layout, dan radius
			sudutnya sendiri.
		</p>

		<div class="chip-row" aria-label="Kategori tema">
			{#each THEME_CATEGORIES as cat}
				<a class="chip" href="#{cat.toLowerCase()}"><span class="dot" aria-hidden="true"></span>{cat}</a>
			{/each}
		</div>

		{#each GROUPS as group}
			{#if group.themes.length > 0}
				<h2 id={group.id} style="margin-top: 52px;">{group.label}</h2>
				<div class="grid-2" style="margin-top: 24px;">
					{#each group.themes as theme}
						<article class="card theme-card">
							<div class="theme-preview" style="background: {theme.tokens?.bg};">
								<ThemePhone {theme} />
							</div>
							<div class="theme-body">
								<span class="badge badge-ready">Sudah bisa dipakai</span>
								{#if theme.category.startsWith('Adat')}
									<span class="badge badge-adat">Adat</span>
								{/if}
								<h3 style="font-size: 25px; margin-top: 12px;">{theme.name}</h3>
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
			{/if}
		{/each}

		<p style="margin-top: 44px;">
			<strong>Catatan jujur:</strong> palet, font, layout, dan radius semua tema di atas sudah
			aktif penuh. Sebagian set ornamen &amp; busana adat khas (misalnya songket, tapis, ukiran)
			masih digambar tim — tema-tema itu sementara tampil dengan ornamen garis minimal &amp;
			busana modern, dan otomatis berganti begitu set-nya jadi, tanpa mengubah tema yang
			sudah kamu pilih.
		</p>
		<p>
			Setiap tema adalah satu set token desain + varian layout + ornamen SVG buatan tim.
			Foto prewedding tidak pernah wajib — semua tema tetap utuh dan cantik dengan nol foto.
		</p>
	</div>
</section>
