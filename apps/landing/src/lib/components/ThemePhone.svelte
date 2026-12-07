<script lang="ts">
	import type { Theme } from '$lib/data';

	export let theme: Theme;
	export let tilt: 'left' | 'right' | 'none' = 'none';
	export let names = 'Sela & Dimas';
	export let date = 'Sabtu, 20 Juni 2026';

	// Pratinjau mini memakai TOKEN ASLI tema (seed migrasi 00009), bukan
	// warna karangan. Tema yang belum jadi tidak pernah dirender di sini.
	const t = theme.tokens ?? { bg: '#FBF7F0', surface: '#FFFFFF', text: '#24382E', accent: '#C6A15B', muted: '#7A6F63' };
</script>

<div
	class="phone"
	class:tilt-left={tilt === 'left'}
	class:tilt-right={tilt === 'right'}
	role="img"
	aria-label="Contoh undangan tema {theme.name}"
>
	<div class="phone-inner" style="background: {t.bg}; color: {t.text};">
		<svg class="cover-ornament" viewBox="0 0 64 10" aria-hidden="true">
			<line x1="0" y1="5" x2="22" y2="5" stroke={t.accent} stroke-width="1.5" />
			<circle cx="32" cy="5" r="3" fill="none" stroke={t.accent} stroke-width="1.5" />
			<line x1="42" y1="5" x2="64" y2="5" stroke={t.accent} stroke-width="1.5" />
		</svg>
		<p class="cover-eyebrow" style="color: {t.muted};">The Wedding of</p>
		<p class="cover-names">{names}</p>
		<p class="cover-date" style="color: {t.muted};">{date}</p>
		<span class="cover-btn" style="background: {t.accent};">Buka Undangan</span>
	</div>
</div>
