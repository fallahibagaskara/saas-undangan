<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import FeatureCard from '$lib/components/FeatureCard.svelte';
	import { FEATURES, REGISTER_URL } from '$lib/data';
</script>

<Seo
	title="Fitur Undangan Digital — RSVP, Amplop, QR Check-in, WA Blast | Undangan Digital"
	description="Fitur undangan digital: RSVP anti-duplikat, amplop digital, link personal per tamu, galeri & video, QR check-in, WA Blast otomatis, dual bahasa, dan live streaming. Label statusnya jujur: sudah jadi atau segera hadir."
	path="/fitur"
/>

<section>
	<div class="wrap">
		<p class="eyebrow">Fitur</p>
		<h1>Semua fitur, dengan label yang jujur</h1>
		<p class="lead">
			Yang bertanda "Sudah jadi" sudah dibangun dan terverifikasi. Yang bertanda "Segera
			hadir" masuk cakupan rilis awal dan sedang dibangun — kami tidak menjualnya sebagai
			sesuatu yang sudah ada.
		</p>
		<div class="grid-3" style="margin-top: 36px;">
			{#each FEATURES as feature}
				<FeatureCard {feature} />
			{/each}
		</div>
		<h2 style="margin-top: 56px;">Yang sengaja belum setara — dan tidak kami sembunyikan</h2>
		<p class="lead">
			Editor drag-and-drop bebas ala Canva (gelombang 2), AI Studio, aplikasi Usher native
			(diganti check-in web di rilis awal), dan jumlah katalog tema (Viding punya 160+
			tema; target rilis kami 40 tema, dijawab dengan kurasi dan laju tambah tema).
		</p>
		<p style="margin-top: 28px;">
			<a class="btn btn-primary" href={REGISTER_URL}>Buat Undangan Gratis Dulu</a>
		</p>
	</div>
</section>
