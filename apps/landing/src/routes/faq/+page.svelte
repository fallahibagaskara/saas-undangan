<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import FaqList from '$lib/components/FaqList.svelte';
	import { FAQS } from '$lib/data';
</script>

<Seo
	title="Pertanyaan Umum — Undangan Digital | Undangan Digital"
	description="Jawaban atas pertanyaan yang paling sering ditanyakan: cara mulai, pembayaran Duitku, masa aktif, ganti tema, subdomain, refund, keamanan data tamu, dan layanan Dibuatkan Admin."
	path="/faq"
/>

<section>
	<div class="wrap">
		<p class="eyebrow">Pertanyaan umum</p>
		<h1>Yang paling sering ditanyakan</h1>
		<div style="margin-top: 32px;">
			<FaqList faqs={FAQS} openFirst />
		</div>
		<p style="margin-top: 28px;">
			Tidak menemukan jawabanmu? Hubungi CS kami lewat WhatsApp (nomor admin menyusul saat
			peluncuran).
		</p>
	</div>
</section>
