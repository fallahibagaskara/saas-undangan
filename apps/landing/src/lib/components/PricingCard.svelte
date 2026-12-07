<script lang="ts">
	import { formatRp, REGISTER_URL, type PackageTier } from '$lib/data';

	export let tier: PackageTier;
	export let showCta = true;
</script>

<article class="card price-card" class:anchor={tier.anchor}>
	{#if tier.anchor}
		<span class="badge badge-anchor">Paling banyak dipilih</span>
	{/if}
	<h3>{tier.name}</h3>
	<p class="price-amount">{formatRp(tier.price)}</p>
	<p>
		<span class="price-strike">{formatRp(tier.strike)}</span>
		<span class="price-compare">
			· banding Viding setara {tier.vidingCompare} — <strong>lebih murah {tier.cheaperPct}%</strong>
		</span>
	</p>
	<ul class="price-features">
		<li>Aktif {tier.active}</li>
		<li>WA Blast otomatis: {tier.blast} pesan</li>
		<li>Galeri: {tier.gallery}</li>
		<li>Tema: {tier.themes}</li>
		<li>{tier.egift}</li>
		<li class:no={!tier.qrCheckin}>QR check-in venue</li>
		<li class:no={!tier.dualLang}>Dual bahasa ID/EN</li>
		<li class:no={!tier.livestream}>Live streaming (section embed)</li>
		<li class:no={!tier.customDomain}>Custom domain</li>
		<li>{tier.invitations}</li>
		<li>Support: {tier.support}</li>
	</ul>
	{#if showCta}
		<a class="btn {tier.anchor ? 'btn-primary' : 'btn-ghost'}" href={REGISTER_URL}
			>Pilih {tier.name}</a
		>
	{/if}
</article>
