<script lang="ts">
	import type { Feature } from '$lib/data';

	export let feature: Feature;
</script>

<article class="card">
	<span class="badge {feature.status === 'jadi' ? 'badge-ready' : 'badge-soon'}">
		{feature.statusLabel}
	</span>
	<h3 style="margin-top: 12px;">{feature.title}</h3>
	<p>{feature.desc}</p>
</article>
