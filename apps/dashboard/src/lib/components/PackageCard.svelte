<script lang="ts">
	import type { PackageDTO } from '../types';
	import { formatIDR } from '../format';

	interface Props {
		pkg: PackageDTO;
		current?: boolean;
		buying?: boolean;
		onBuy?: (code: string) => void;
	}

	let { pkg, current = false, buying = false, onBuy }: Props = $props();

	// Daftar fitur dibaca dari limits API — apa adanya, tanpa klaim tambahan.
	function features(p: PackageDTO): string[] {
		const l = p.limits;
		const out: string[] = [];
		out.push(
			l.invitations == null
				? 'Undangan tanpa batas wajar'
				: `${l.invitations} undangan aktif`
		);
		out.push(
			l.active_months == null ? 'Aktif selamanya' : `Aktif ${l.active_months} bulan`
		);
		if (l.wa_blast_quota != null) out.push(`${l.wa_blast_quota} pesan WA Blast`);
		out.push(
			l.gallery_assets == null
				? 'Galeri foto tanpa batas wajar'
				: `${l.gallery_assets} foto galeri`
		);
		if ((l.gallery_videos ?? 0) > 0) out.push(`${l.gallery_videos} video galeri`);
		if (l.e_gift) out.push('E-Gift / E-Angpao');
		if (l.qr_checkin) out.push('QR Check-in tamu');
		if (l.dual_language) out.push('Undangan dual bahasa');
		if (l.live_stream_embed) out.push('Embed live streaming');
		if (l.custom_domain) out.push('Domain sendiri');
		if (l.support_priority) out.push('Dukungan prioritas');
		return out;
	}
</script>

<article class="card pkg" class:current aria-label="Paket {pkg.name}">
	<div class="pkg-head">
		<h3>{pkg.name}</h3>
		{#if current}<span class="chip chip-green">Paketmu</span>{/if}
	</div>
	<p class="price num">
		{#if pkg.strikethrough_price_idr && pkg.strikethrough_price_idr > pkg.price_idr}
			<s class="strike">{formatIDR(pkg.strikethrough_price_idr)}</s>
		{/if}
		<strong>{formatIDR(pkg.price_idr)}</strong>
		<span class="muted small">/ undangan</span>
	</p>
	<ul>
		{#each features(pkg) as f (f)}
			<li>{f}</li>
		{/each}
	</ul>
	{#if onBuy}
		<button class="btn {current ? 'btn-ghost' : 'btn-primary'} btn-block" disabled={buying || current} onclick={() => onBuy?.(pkg.code)}>
			{#if current}
				Paket aktif
			{:else if buying}
				Memproses…
			{:else}
				Pilih {pkg.name}
			{/if}
		</button>
	{/if}
</article>

<style>
	.pkg {
		display: flex;
		flex-direction: column;
	}
	.pkg.current {
		border-color: var(--pinus);
		box-shadow: 0 0 0 1px var(--pinus), var(--shadow-card);
	}
	.pkg-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.5rem;
	}
	.pkg-head h3 {
		margin: 0;
	}
	.price {
		margin: 0.6rem 0 0.9rem;
	}
	.price strong {
		font-size: 1.5rem;
		color: var(--pinus);
	}
	.strike {
		/* Harga coret adalah informasi harga — pakai --ink-muted (6,61:1)
		   agar lulus AA; --ink-faint (3,57:1) terlalu redup. */
		color: var(--ink-muted);
		font-size: 0.95rem;
		margin-right: 0.4rem;
	}
	ul {
		margin: 0 0 1rem;
		padding: 0;
		list-style: none;
		flex: 1;
	}
	li {
		padding: 0.3rem 0 0.3rem 1.5rem;
		position: relative;
		font-size: 0.95rem;
	}
	li::before {
		content: '✓';
		position: absolute;
		left: 0;
		color: var(--pinus);
		font-weight: 800;
	}
</style>
