<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import Header from '$lib/components/Header.svelte';
	import Footer from '$lib/components/Footer.svelte';

	let { children }: { children: Snippet } = $props();
</script>

<a href="#konten" style="position:absolute;left:-9999px;">Lewati ke konten</a>
<Header />
<main id="konten">
	{@render children()}
</main>
<Footer />
