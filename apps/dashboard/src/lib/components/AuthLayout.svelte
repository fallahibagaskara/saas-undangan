<script lang="ts">
	// Bingkai halaman auth (login/daftar/lupa password) — kartu tengah di atas
	// krem, judul display Fraunces, tanpa sidebar.
	interface Props {
		title: string;
		subtitle?: string;
		children?: import('svelte').Snippet;
	}
	let { title, subtitle, children }: Props = $props();
</script>

<div class="auth-wrap">
	<div class="auth-card card">
		<p class="brand" aria-hidden="true"><span>✦</span> Undangan Digital</p>
		<h1>{title}</h1>
		{#if subtitle}<p class="muted">{subtitle}</p>{/if}
		{@render children?.()}
	</div>
	<p class="auth-foot muted small">
		Dengan melanjutkan, kamu menyetujui syarat layanan & kebijakan privasi platform.
	</p>
</div>

<style>
	.auth-wrap {
		min-height: 100svh;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		padding: 1.5rem 1rem;
	}
	.auth-card {
		width: 100%;
		max-width: 440px;
		padding: 1.6rem 1.5rem;
	}
	.brand {
		font-family: var(--font-display);
		font-weight: 700;
		color: var(--pinus);
		font-size: 1.05rem;
		margin-bottom: 1rem;
	}
	.brand span {
		color: var(--emas);
	}
	.auth-foot {
		max-width: 440px;
		text-align: center;
		margin-top: 1rem;
	}
	:global(.auth-card h1) {
		margin-bottom: 0.4rem;
	}
</style>
