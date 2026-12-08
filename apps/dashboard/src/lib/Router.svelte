<script lang="ts">
	import type { Component } from 'svelte';
	import { location } from './router';
	import type { RouteDef, WrappedRoute } from './router';

	// Router History API: cocokkan $location (pathname) dengan pola rute.
	// Pola mendukung segmen dinamis `:nama` (cth. /design/:id) dan '*'
	// sebagai penangkap-semua. Komponen dirender ulang penuh pada setiap
	// perubahan path ({#key}) — paritas perilaku svelte-spa-router, agar
	// tidak ada state halaman basi yang terbawa antar rute.
	interface Props {
		routes: Record<string, RouteDef>;
	}
	let { routes }: Props = $props();

	interface Match {
		def: RouteDef;
		params: Record<string, string> | null;
	}

	function isWrapped(def: RouteDef): def is WrappedRoute {
		return typeof def === 'object' && def !== null && 'component' in def;
	}

	function match(path: string): Match | null {
		// Samakan perlakuan garis miring akhir: /acara/ == /acara.
		const clean = path.length > 1 ? path.replace(/\/+$/, '') : path;
		for (const [pattern, def] of Object.entries(routes)) {
			if (pattern === '*') return { def, params: null };
			const pSegs = pattern.split('/').filter(Boolean);
			const aSegs = clean.split('/').filter(Boolean);
			if (pSegs.length !== aSegs.length) continue;
			const params: Record<string, string> = {};
			let ok = true;
			for (let i = 0; i < pSegs.length; i++) {
				const p = pSegs[i];
				if (p.startsWith(':')) {
					params[p.slice(1)] = decodeURIComponent(aSegs[i]);
				} else if (p !== aSegs[i]) {
					ok = false;
					break;
				}
			}
			if (ok) return { def, params: Object.keys(params).length ? params : null };
		}
		return null;
	}

	const matched = $derived(match($location));
	const wrapped = $derived(matched && isWrapped(matched.def) ? matched.def : null);
	const plain = $derived(
		// eslint-disable-next-line @typescript-eslint/no-explicit-any
		matched && !isWrapped(matched.def) ? (matched.def as Component<any>) : null
	);
</script>

{#key $location}
	{#if wrapped}
		{@const C = wrapped.component}
		<C {...(wrapped.props ?? {})} params={matched?.params ?? null} />
	{:else if plain}
		{@const C = plain}
		<C />
	{/if}
{/key}
