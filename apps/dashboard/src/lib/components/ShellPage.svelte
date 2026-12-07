<script lang="ts">
	import type { Component } from 'svelte';
	import Shell from './Shell.svelte';

	// Pembungkus halaman terproteksi: Shell (sidebar/bottom bar) + halaman.
	// Guard sesi ditangani App.svelte (efek lokasi) — komponen ini murni layout.
	// `params` dari svelte-spa-router (cth. {id} untuk /design/:id) diteruskan
	// ke halaman agar rute dinamis menerima prop-nya.
	interface Props {
		page: Component;
		params?: Record<string, string> | null;
	}
	let { page, params }: Props = $props();
</script>

<Shell>
	{@const Page = page}
	<Page {...(params ?? {})} />
</Shell>
