<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import ThemePhone from '$lib/components/ThemePhone.svelte';
	import FeatureCard from '$lib/components/FeatureCard.svelte';
	import PricingCard from '$lib/components/PricingCard.svelte';
	import FaqList from '$lib/components/FaqList.svelte';
	import {
		FAQS,
		FEATURES,
		INCLUDED_ALL,
		PACKAGES,
		REGISTER_URL,
		SITE_URL,
		THEMES
	} from '$lib/data';

	const readyThemes = THEMES.filter((t) => t.status === 'jadi');
	// Beranda menampilkan 6 tema jangkar saja; katalog lengkap 40 tema
	// ada di /tema.
	const homeThemes = readyThemes.filter((t) =>
		['arunika', 'siger-emas', 'paes-ageng', 'suntiang-gadang', 'ulos-hangoluan', 'mega-mendung'].includes(t.slug)
	);
	const heroFeatures = FEATURES.slice(0, 6);

	const jsonLd = {
		'@context': 'https://schema.org',
		'@graph': [
			{
				'@type': 'Organization',
				name: 'Undangan Digital',
				url: SITE_URL,
				description:
					'Platform undangan digital pernikahan: harga jujur, tema adat digambar serius, halaman ringan.'
			},
			{
				'@type': 'Product',
				name: 'Undangan Digital Pernikahan',
				description:
					'Undangan digital pernikahan dengan RSVP anti-duplikat, amplop digital, link personal per tamu, dan tema adat.',
				offers: PACKAGES.map((p) => ({
					'@type': 'Offer',
					name: p.name,
					price: p.price,
					priceCurrency: 'IDR',
					availability: 'https://schema.org/InStock'
				}))
			}
		]
	};
</script>

<Seo
	title="Undangan Digital Pernikahan — Cantik, Ringan, Harga Jujur"
	description="Buat undangan digital pernikahan mulai Rp 149.000 — lebih murah sampai 55% dari Viding, dengan RSVP anti-duplikat, amplop digital, link personal per tamu, dan tema adat Sunda yang digambar serius. Rakit dulu, bayar saat mau disebar."
	path="/"
	jsonLd={jsonLd}
/>

<!-- 1. Hero -->
<section class="hero" aria-labelledby="hero-title">
	<div class="wrap hero-grid">
		<div>
			<p class="eyebrow">Undangan digital pernikahan</p>
			<h1 id="hero-title">
				Hari bahagiamu, <span class="accent-word">tanpa bikin kantong bolong.</span>
			</h1>
			<p class="lead">
				Buat undangan digital yang cantik mulai <strong>Rp 149.000</strong> — lebih murah
				sampai 55% dari Viding, dengan fitur yang setara: RSVP anti-duplikat, amplop
				digital, QR check-in, dan tema adat yang digambar serius.
			</p>
			<div class="hero-cta">
				<a class="btn btn-primary" href={REGISTER_URL}>Buat Undangan Gratis Dulu</a>
				<a class="btn btn-ghost" href="/tema">Lihat Tema</a>
			</div>
			<ul class="hero-trust">
				<li>Tanpa kartu kredit</li>
				<li>Rakit dulu, bayar saat mau disebar</li>
				<li>Aktif 12 bulan</li>
			</ul>
		</div>
		<div class="hero-phones" aria-hidden="false">
			<div>
				<ThemePhone theme={readyThemes[1]} tilt="left" />
				<p class="phone-caption">Tema Siger Emas — Adat Sunda</p>
			</div>
			<div>
				<ThemePhone theme={readyThemes[0]} tilt="right" />
				<p class="phone-caption">Tema Arunika — Modern</p>
			</div>
		</div>
	</div>
</section>

<!-- 2. Strip kategori tema -->
<section aria-labelledby="kategori-title" style="padding-top: 0;">
	<div class="wrap">
		<h2 id="kategori-title">Cari gaya yang paling kamu</h2>
		<div class="chip-row">
			<a class="chip" href="/tema#modern"><span class="dot" aria-hidden="true"></span>Modern</a>
			<a class="chip" href="/tema#klasik"><span class="dot" aria-hidden="true"></span>Klasik</a>
			<a class="chip" href="/tema#adat"><span class="dot" aria-hidden="true"></span>Adat</a>
			<a class="chip" href="/tema#floral"><span class="dot" aria-hidden="true"></span>Floral</a>
			<a class="chip" href="/tema#minimal"><span class="dot" aria-hidden="true"></span>Minimal</a>
			<a class="chip" href="/tema#moody"><span class="dot" aria-hidden="true"></span>Moody</a>
		</div>
	</div>
</section>

<!-- 3. Katalog tema (pratinjau) -->
<section aria-labelledby="tema-title" style="background: #fff; border-block: 1px solid var(--garis);">
	<div class="wrap">
		<p class="eyebrow">Katalog tema</p>
		<h2 id="tema-title">40 tema sudah bisa dipakai</h2>
		<p class="lead">
			Katalog rilis kami lengkap: 40 tema aktif di dashboard — adat, floral, klasik,
			modern, sampai moody. Di bawah ini enam tema jangkar kami; sisanya ada di katalog.
		</p>
		<div class="grid-2" style="margin-top: 32px;">
			{#each homeThemes as theme}
				<article class="card theme-card">
					<div class="theme-preview" style="background: {theme.tokens?.bg};">
						<ThemePhone {theme} />
					</div>
					<div class="theme-body">
						<span class="badge badge-ready">Sudah bisa dipakai</span>
						{#if theme.category.startsWith('Adat')}
							<span class="badge badge-adat">Adat</span>
						{/if}
						<h3 style="margin-top: 12px;">{theme.name}</h3>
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
					</div>
				</article>
			{/each}
		</div>
		<p style="margin-top: 28px;">
			<strong>Catatan jujur:</strong> sebagian set ornamen &amp; busana adat khas masih
			digambar — tema terkait sementara tampil dengan ornamen garis minimal &amp; busana
			modern, lalu otomatis berganti begitu set-nya jadi.
		</p>
		<p><a class="btn btn-ghost" href="/tema">Lihat Semua Tema</a></p>
	</div>
</section>

<!-- 4. Fitur inti -->
<section aria-labelledby="fitur-title">
	<div class="wrap">
		<p class="eyebrow">Fitur inti</p>
		<h2 id="fitur-title">Yang kamu butuhkan, tanpa yang tidak</h2>
		<p class="lead">
			Enam hal yang paling dipakai pasangan dan tamu. Labelnya jujur: yang sudah jadi
			ditandai, yang masih dibangun juga ditandai.
		</p>
		<div class="grid-3" style="margin-top: 32px;">
			{#each heroFeatures as feature}
				<FeatureCard {feature} />
			{/each}
		</div>
		<p style="margin-top: 24px;"><a href="/fitur">Lihat semua fitur →</a></p>
	</div>
</section>

<!-- 5. Pembeda -->
<section aria-labelledby="beda-title" style="background: var(--pinus); color: #fff;">
	<div class="wrap">
		<p class="eyebrow" style="color: var(--emas);">Kenapa kami</p>
		<h2 id="beda-title" style="color: #fff;">Tiga hal yang kami pegang</h2>
		<div class="grid-3" style="margin-top: 32px;">
			<div>
				<h3 style="color: #fff;">Harga jujur</h3>
				<p style="color: rgba(255,255,255,0.85);">
					Semua isi paket tertulis penuh — tanpa "lihat detail (+10)". E-Gift sudah
					termasuk sejak Tingkat 1; di Viding baru ada di Intimate Rp 670.000.
				</p>
			</div>
			<div>
				<h3 style="color: #fff;">Tema adat digambar serius</h3>
				<p style="color: rgba(255,255,255,0.85);">
					Siger Emas memakai ornamen dan karakter pasangan bersiger SVG yang digambar
					tim sendiri — bukan foto stok. Sunda, Jawa, Minang, Batak, dan Bali menyusul.
				</p>
			</div>
			<div>
				<h3 style="color: #fff;">Ringan &amp; cepat</h3>
				<p style="color: rgba(255,255,255,0.85);">
					Undangan terbit sebagai halaman statis — tanpa database yang harus ditanya
					saat tamu membuka link. Snapshot undangan kami terukur 39 KB.
				</p>
			</div>
		</div>
	</div>
</section>

<!-- 6. Harga -->
<section aria-labelledby="harga-title">
	<div class="wrap">
		<p class="eyebrow">Harga — sementara</p>
		<h2 id="harga-title">Sekali bayar, tanpa langganan</h2>
		<p class="lead">
			Tiga tingkat, sekali bayar per undangan. Harga di bawah ini masih sementara — harga
			final ditentukan setelah development selesai.
		</p>
		<div class="price-grid" style="margin-top: 40px;">
			{#each PACKAGES as tier}
				<PricingCard {tier} />
			{/each}
		</div>
		<h3 style="margin-top: 40px;">Semua paket termasuk:</h3>
		<p>{INCLUDED_ALL.join(' · ')}</p>
		<p style="margin-top: 16px;"><a class="btn btn-ghost" href="/harga">Lihat Harga &amp; Add-on Lengkap</a></p>
	</div>
</section>

<!-- 7. Cara kerja -->
<section aria-labelledby="cara-title" style="background: #fff; border-block: 1px solid var(--garis);">
	<div class="wrap">
		<p class="eyebrow">Cara kerja</p>
		<h2 id="cara-title">Dari daftar sampai disebar, ±15 menit</h2>
		<div class="steps" style="margin-top: 32px;">
			<div class="step">
				<div class="step-num" aria-hidden="true">1</div>
				<h3>Daftar</h3>
				<p>Cukup email atau nomor WhatsApp — verifikasi lewat link email atau OTP WA.</p>
			</div>
			<div class="step">
				<div class="step-num" aria-hidden="true">2</div>
				<h3>Pilih tema &amp; isi data</h3>
				<p>Data mempelai, acara, galeri, rekening — semuanya bisa dirakit dulu sebagai draft.</p>
			</div>
			<div class="step">
				<div class="step-num" aria-hidden="true">3</div>
				<h3>Bayar</h3>
				<p>QRIS, virtual account, e-wallet, retail, atau kartu — lewat Duitku.</p>
			</div>
			<div class="step">
				<div class="step-num" aria-hidden="true">4</div>
				<h3>Sebar link &amp; pantau RSVP</h3>
				<p>Terbitkan undangan, kirim link personal ke tamu, dan pantau RSVP dari dashboard.</p>
			</div>
		</div>
	</div>
</section>

<!-- 8. FAQ singkat -->
<section aria-labelledby="faq-title">
	<div class="wrap">
		<p class="eyebrow">Pertanyaan umum</p>
		<h2 id="faq-title">Yang paling sering ditanyakan</h2>
		<div style="margin-top: 28px;">
			<FaqList faqs={FAQS.slice(0, 4)} openFirst />
		</div>
		<p style="margin-top: 20px;"><a href="/faq">Lihat semua pertanyaan →</a></p>
	</div>
</section>

<!-- 9. CTA penutup -->
<section style="padding-top: 0;">
	<div class="wrap">
		<div class="cta-band">
			<h2>Siap merangkai hari bahagiamu?</h2>
			<p>
				Daftar gratis, rakit undanganmu dulu — bayar hanya saat kamu mau menerbitkannya.
			</p>
			<div class="btn-row">
				<a class="btn btn-light" href={REGISTER_URL}>Buat Undangan Gratis Dulu</a>
				<a class="btn btn-ghost" style="color:#fff;border-color:#fff;" href="/tema">Lihat Tema</a>
			</div>
		</div>
	</div>
</section>
