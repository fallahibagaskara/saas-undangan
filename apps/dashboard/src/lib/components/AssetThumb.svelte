<!-- Thumbnail aset media.
     Bila storage_key diketahui -> URL langsung (/media/<key>).
     Bila hanya id yang diketahui (aset dari perangkat lain) -> tebak ekstensi
     png -> jpg -> webp -> gif; bila semua gagal tampilkan kotak placeholder. -->
<script lang="ts">
	import { mediaUrl } from '../media';

	interface Props {
		assetId: string;
		storageKey?: string | null;
		contentType?: string | null;
		alt?: string;
	}
	let { assetId, storageKey = null, contentType = null, alt = 'Aset media' }: Props = $props();

	const EXTS = ['png', 'jpg', 'webp', 'gif'];
	let extIdx = $state(0);
	let failed = $state(false);

	const src = $derived(
		storageKey
			? mediaUrl(storageKey)
			: failed
				? null
				: `/media/media/${assetId}.${EXTS[extIdx]}`
	);
	const isVideo = $derived(
		(contentType ?? '').startsWith('video/') || (!storageKey && false)
	);

	function onError() {
		if (storageKey) {
			failed = true;
			return;
		}
		if (extIdx < EXTS.length - 1) extIdx++;
		else failed = true;
	}
</script>

{#if src && !isVideo}
	<img {src} {alt} loading="lazy" onerror={onError} />
{:else if isVideo}
	<div class="thumb-video" aria-label="Video">▶ Video</div>
{:else}
	<div class="thumb-none" aria-label="Pratinjau tidak tersedia">Aset<br />{assetId.slice(0, 8)}…</div>
{/if}

<style>
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		display: block;
	}
	.thumb-video,
	.thumb-none {
		width: 100%;
		height: 100%;
		display: flex;
		align-items: center;
		justify-content: center;
		text-align: center;
		font-size: 0.8rem;
		font-weight: 700;
		color: var(--ink-muted);
		background: var(--krem-soft);
		padding: 0.4rem;
	}
	.thumb-video {
		color: var(--pinus);
	}
</style>
