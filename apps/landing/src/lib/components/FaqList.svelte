<script lang="ts">
	import type { Faq } from '$lib/data';

	export let faqs: Faq[];
	export let openFirst = false;
</script>

<div class="faq-list">
	{#each faqs as faq, i}
		<details open={openFirst && i === 0}>
			<summary>{faq.q}</summary>
			<p>{faq.a}</p>
		</details>
	{/each}
</div>
