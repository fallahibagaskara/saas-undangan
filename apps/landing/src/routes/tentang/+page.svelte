<script lang="ts">
	import Seo from '$lib/components/Seo.svelte';
	import { REGISTER_URL } from '$lib/data';
</script>

<Seo
	title="Tentang Kami — Undangan Digital | Undangan Digital"
	description="Kami membangun undangan digital yang harga jujur, tema adatnya digambar serius, dan halamannya ringan. Tanpa testimoni karangan, tanpa janji jumlah tema yang belum ada."
	path="/tentang"
/>

<section>
	<div class="wrap" style="max-width: 760px;">
		<p class="eyebrow">Tentang kami</p>
		<h1>Undangan digital yang jujur harganya</h1>
		<p class="lead">
			Kami membangun platform ini karena pasar undangan digital di Indonesia punya dua
			masalah yang terus berulang: harga yang membengkak lewat add-on, dan tema yang
			asal-asalan. Kami menjawab keduanya dengan cara yang sederhana — tulis semua isi
			paket di depan, dan gambar tema adat dengan serius.
		</p>
		<h2>Apa yang kami janjikan</h2>
		<ul>
			<li>
				<strong>Harga jujur.</strong> Semua isi paket tertulis penuh. E-Gift sudah termasuk
				sejak tingkat termurah — di Viding baru ada di Intimate.
			</li>
			<li>
				<strong>Tema adat digambar serius.</strong> Sunda, Jawa, Minang, Batak, dan Bali —
				ornamen dan karakter pasangan digambar sebagai SVG oleh tim sendiri.
			</li>
			<li>
				<strong>Ringan dan cepat.</strong> Undangan terbit sebagai halaman statis. Snapshot
				undangan kami terukur 39 KB — tanpa database yang harus ditanya saat tamu membuka
				link.
			</li>
			<li>
				<strong>Onboarding termudah.</strong> Daftar, pilih tema, isi data, bayar saat mau
				disebar. Lima langkah di dashboard, tanpa menu yang membanjiri.
			</li>
		</ul>
		<h2>Apa yang tidak kami lakukan</h2>
		<ul>
			<li>
				Kami <strong>tidak mengarang testimoni</strong>. Sebelum ada pengguna nyata, halaman
				ini tidak akan menampilkan satu pun kutipan "pengguna bahagia".
			</li>
			<li>
				Kami <strong>tidak mengklaim tema yang belum jadi</strong>. Katalog hanya menampilkan
				tema yang sudah bisa dipakai, lengkap dengan ornamen &amp; busana khasnya yang
				sudah digambar — status tiap tema kami tulis apa adanya di katalog.
			</li>
			<li>
				Kami <strong>tidak menyembunyikan batas</strong>. Kuota galeri, video, dan WA Blast
				tertulis di halaman harga — bukan di syarat kecil.
			</li>
		</ul>

		<h2 id="ketentuan">Ketentuan layanan</h2>
		<p>
			Satu paket berlaku untuk satu undangan (Tingkat 3: dua undangan). Masa aktif Tingkat
			1 dan 2 adalah 12 bulan sejak diterbitkan; Tingkat 3 selamanya. Undangan yang
			melanggar hukum atau memuat konten yang dilarang dapat ditangguhkan. Perubahan harga
			di masa depan tidak memengaruhi paket yang sudah dibeli — snapshot paket dibekukan
			saat order dibuat.
		</p>
		<h2 id="privasi">Kebijakan privasi</h2>
		<p>
			Data tamu hanya dapat dilihat pemilik undangan. Link personal tamu memakai token
			acak, bukan nama polos di URL. Nomor rekening hanya tampil ke tamu yang membuka
			undanganmu. Kami tidak menjual data pengguna atau tamu ke pihak mana pun. Detail
			penuh kebijakan privasi dan pemrosesan data (UU PDP) diterbitkan sebelum peluncuran.
		</p>
		<p style="margin-top: 32px;">
			<a class="btn btn-primary" href={REGISTER_URL}>Buat Undangan Gratis Dulu</a>
		</p>
	</div>
</section>
