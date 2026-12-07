<script lang="ts">
	// Halaman sprint berikutnya — judul + deskripsi jujur, BUKAN halaman kosong.
	interface Props {
		title: string;
		desc: string;
		coming: string;
	}
	let { title, desc, coming }: Props = $props();
</script>

<div class="page">
	<div class="page-head">
		<h1>{title}</h1>
		<p>{desc}</p>
	</div>
	<div class="card">
		<h2>Segera hadir</h2>
		<p class="muted">{coming}</p>
		<p class="small empty-note">
			Halaman ini sengaja ditampilkan apa adanya — fiturnya dibangun pada sprint
			berikutnya, bukan disembunyikan.
		</p>
	</div>
</div>
