<script lang="ts">
	// Widget Turnstile (backlog B-2) untuk form OTP & register.
	// - action WAJIB sama dengan yang diperiksa server
	//   ("otp_request" / "register") — token untuk action lain ditolak.
	// - token terikat dua arah (bind:token); kosong sampai widget lolos.
	// - reset() dipanggil form setelah submit/gagal: token sekali pakai.
	// - Tanpa VITE_TURNSTILE_SITE_KEY (dev lokal) komponen tidak
	//   merender apa pun dan token tetap kosong.
	import { onDestroy, onMount } from 'svelte';
	import { TURNSTILE_SITE_KEY, loadTurnstile, turnstileEnabled } from '../turnstile';

	interface Props {
		action: 'otp_request' | 'register';
		token?: string;
	}
	let { action, token = $bindable('') }: Props = $props();

	let container: HTMLDivElement | undefined = $state();
	let widgetId: string | undefined;
	let loadError = $state('');

	export function reset() {
		token = '';
		if (widgetId !== undefined && window.turnstile) {
			window.turnstile.reset(widgetId);
		}
	}

	onMount(async () => {
		if (!turnstileEnabled || !container) return;
		try {
			const turnstile = await loadTurnstile();
			if (!container) return;
			widgetId = turnstile.render(container, {
				sitekey: TURNSTILE_SITE_KEY,
				action,
				language: 'id',
				theme: 'auto',
				callback: (t: string) => {
					token = t;
					loadError = '';
				},
				'expired-callback': () => {
					token = '';
				},
				'error-callback': () => {
					token = '';
					loadError = 'Pemeriksaan keamanan gagal dimuat. Muat ulang halaman, ya.';
				},
				'timeout-callback': () => {
					token = '';
				}
			});
		} catch {
			loadError = 'Pemeriksaan keamanan gagal dimuat. Muat ulang halaman, ya.';
		}
	});

	onDestroy(() => {
		if (widgetId !== undefined && window.turnstile) {
			window.turnstile.remove(widgetId);
		}
	});
</script>

{#if turnstileEnabled}
	<div class="turnstile-box">
		<div bind:this={container}></div>
		{#if loadError}<p class="error" role="alert">{loadError}</p>{/if}
	</div>
{/if}

<style>
	.turnstile-box {
		margin: 0 0 1rem;
		min-height: 65px;
	}
</style>
