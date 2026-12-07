<script lang="ts">
	import { REGISTER_URL } from '$lib/data';
</script>

<footer class="site-footer">
	<div class="wrap">
		<div class="footer-grid">
			<div>
				<p class="footer-brand">✦ Undangan Digital</p>
				<p style="font-size: 15px; max-width: 320px;">
					Undangan digital pernikahan yang cantik, ringan, dan jujur harganya. Rakit dulu,
					bayar saat mau disebar.
				</p>
			</div>
			<div>
				<h3>Produk</h3>
				<ul>
					<li><a href="/tema">Katalog Tema</a></li>
					<li><a href="/fitur">Fitur</a></li>
					<li><a href="/harga">Harga</a></li>
					<li><a href={REGISTER_URL}>Buat Undangan</a></li>
				</ul>
			</div>
			<div>
				<h3>Bantuan</h3>
				<ul>
					<li><a href="/faq">Pertanyaan Umum</a></li>
					<li><a href="/tentang">Tentang Kami</a></li>
					<li><a href="/tentang#ketentuan">Ketentuan Layanan</a></li>
					<li><a href="/tentang#privasi">Kebijakan Privasi</a></li>
				</ul>
			</div>
			<div>
				<h3>Mulai</h3>
				<ul>
					<li><a href={REGISTER_URL}>Daftar gratis</a></li>
					<li><a href="/harga">Lihat paket</a></li>
					<li><a href="/tema">Lihat tema</a></li>
				</ul>
			</div>
		</div>
		<div class="footer-bottom">
			<p>
				© 2026 Undangan Digital. Harga yang tampil adalah harga sementara — harga final
				ditentukan setelah development selesai. Nama platform final menyusul.
			</p>
		</div>
	</div>
</footer>
