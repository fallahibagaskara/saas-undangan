<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import PricingCard from '$lib/components/PricingCard.svelte';
	import { ADDONS, INCLUDED_ALL, PACKAGES, SITE_URL } from '$lib/data';

	const jsonLd = {
		'@context': 'https://schema.org',
		'@type': 'Product',
		name: 'Undangan Digital Pernikahan',
		description:
			'Undangan digital pernikahan: sekali bayar per undangan, tiga tingkat paket.',
		offers: PACKAGES.map((p) => ({
			'@type': 'Offer',
			name: p.name,
			price: p.price,
			priceCurrency: 'IDR',
			availability: 'https://schema.org/InStock'
		}))
	};
</script>

<Seo
	title="Harga Undangan Digital — Mulai Rp 149.000 | Undangan Digital"
	description="Tiga tingkat paket undangan digital: Rp 149.000, Rp 299.000, dan Rp 449.000 — sekali bayar, tanpa langganan. Lebih murah 47–55% dari Viding. Harga sementara; harga final ditentukan setelah development selesai."
	path="/harga"
	jsonLd={jsonLd}
/>

<section>
	<div class="wrap">
		<p class="eyebrow">Harga</p>
		<h1>Sekali bayar, tanpa langganan</h1>
		<p class="lead">
			Tiga tingkat, satu undangan per paket (Tingkat 3: dua undangan). Harga di bawah ini
			<strong>masih sementara</strong> — harga final, nama paket final, dan masa aktif final
			ditentukan owner setelah development selesai.
		</p>

		<div class="price-grid" style="margin-top: 40px;">
			{#each PACKAGES as tier}
				<PricingCard {tier} />
			{/each}
		</div>

		<h2 style="margin-top: 56px;">Perbandingan dengan Viding</h2>
		<p class="lead">
			Angka Viding di bawah ini terverifikasi dari dashboard Viding pada 7 Desember 2026:
			Basic Rp 300.000, Intimate Rp 670.000, Royal Rp 850.000.
		</p>
		<div class="table-scroll" style="margin-top: 24px;">
			<table class="compare-table">
				<thead>
					<tr>
						<th scope="col">Paket kami</th>
						<th scope="col">Harga kami</th>
						<th scope="col">Viding setara</th>
						<th scope="col">Lebih murah</th>
					</tr>
				</thead>
				<tbody>
					{#each PACKAGES as tier}
						<tr>
							<td><strong>{tier.name}</strong></td>
							<td>Rp {tier.price.toLocaleString('id-ID')}</td>
							<td>{tier.vidingCompare}</td>
							<td><strong>−{tier.cheaperPct}%</strong></td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>

		<h2 style="margin-top: 56px;">Semua paket termasuk</h2>
		<ul class="price-features" style="columns: 2; column-gap: 40px;">
			{#each INCLUDED_ALL as item}
				<li>{item}</li>
			{/each}
		</ul>

		<h2 style="margin-top: 56px;">Add-on</h2>
		<p class="lead">Tambahan yang bisa dibeli kapan saja, di luar paket.</p>
		<div class="table-scroll" style="margin-top: 24px;">
			<table class="compare-table">
				<thead>
					<tr>
						<th scope="col">Add-on</th>
						<th scope="col">Harga</th>
						<th scope="col">Catatan</th>
					</tr>
				</thead>
				<tbody>
					{#each ADDONS as addon}
						<tr>
							<td><strong>{addon.name}</strong></td>
							<td>{addon.price}</td>
							<td>{addon.note}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<p class="price-note">
			Biaya payment gateway (Duitku) ditanggung siapa — dibebankan ke pembeli, diserap ke
			harga, atau ditampilkan terpisah — adalah bagian dari keputusan harga final owner.
		</p>
	</div>
</section>
