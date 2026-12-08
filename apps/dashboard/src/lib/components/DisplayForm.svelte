<!-- Grup "Atur Tampilan" Fase A (design/editor-evolution.md §3.1, §3.2, §3.4):
     properti tampilan per section — objek `display` bersama + timpaan teks
     eyebrow/heading. Semua pilihan adalah enum dari daftar aman; warna
     aksen dipilih sebagai chip swatch yang BENAR-BENAR didefinisikan tema
     undangan (server menolak accent di luar swatch tema dengan 400).
     Nilai kosong pada select = kunci dihapus = "Bawaan tema" (perilaku
     renderer hari ini persis). Perubahan diteruskan ke induk lewat
     onChange(config); penyimpanan tetap tombol Simpan di induk. -->
<script lang="ts">
	import { ACCENT_LABELS, DISPLAY_FIELDS, type AccentChoice, type SectionDisplay } from '../sections';

	interface Props {
		config: Record<string, unknown>;
		/** Pilihan aksen yang tersedia di tema undangan ini (selalu memuat "tema"). */
		accents: AccentChoice[];
		/** true bila tipe section ini punya eyebrow/heading di skemanya. */
		showTitles: boolean;
		/** Awalan id unik per section agar label terhubung benar walau tipe sama diduplikat. */
		idPrefix: string;
		onChange: (config: Record<string, unknown>) => void;
	}
	let { config, accents, showTitles, idPrefix, onChange }: Props = $props();

	const display = $derived.by((): SectionDisplay => {
		const d = config.display;
		return d && typeof d === 'object' ? (d as SectionDisplay) : {};
	});
	const eyebrow = $derived(typeof config.eyebrow === 'string' ? config.eyebrow : '');
	const heading = $derived(typeof config.heading === 'string' ? config.heading : '');
	const hasOverrides = $derived(
		Object.keys(display).length > 0 || eyebrow !== '' || heading !== ''
	);

	// Grup mulai terbuka bila section sudah punya timpaan (agar terlihat).
	// Ini potret SEKALI saat komponen lahir (konstanta, bukan state reaktif):
	// sesudah itu buka/tutup sepenuhnya perilaku native <details> — mengikat
	// `open` secara reaktif ke hasOverrides akan menutup grup sendiri tepat
	// saat "Atur ulang tampilan" diklik dari dalamnya.
	// svelte-ignore state_referenced_locally — disengaja: potret awal saja.
	const initiallyOpen = hasOverrides;

	const accentValue = $derived(display.accent ?? '');
	// Accent tersimpan yang tidak lagi didefinisikan tema aktif (mis. tema
	// diganti sesudah accent dipilih): tampil sebagai penanda tidak-valid,
	// BUKAN sebagai pilihan — user harus memilih ulang agar bisa disimpan.
	const accentKnown = $derived(
		accentValue === '' || accents.some((a) => a.key === accentValue)
	);

	function setDisplay(key: string, value: string) {
		const next: Record<string, unknown> = { ...display };
		if (value === '') delete next[key];
		else next[key] = value;
		const cfg = { ...config };
		if (Object.keys(next).length === 0) delete cfg.display;
		else cfg.display = next;
		onChange(cfg);
	}

	function setText(key: 'eyebrow' | 'heading', value: string) {
		const cfg = { ...config };
		// Kosong ≡ tidak menimpa — kunci dibuang, renderer memakai teks bawaan.
		if (value.trim() === '') delete cfg[key];
		else cfg[key] = value;
		onChange(cfg);
	}

	function resetDisplay() {
		const cfg = { ...config };
		delete cfg.display;
		delete cfg.eyebrow;
		delete cfg.heading;
		onChange(cfg);
	}
</script>

<details class="display-group" open={initiallyOpen || undefined}>
	<summary>
		Atur Tampilan
		{#if hasOverrides}<span class="chip chip-grey">Diubah dari bawaan tema</span>{/if}
	</summary>

	{#each DISPLAY_FIELDS as f (f.key)}
		<div class="field">
			<label for="{idPrefix}-{f.key}">{f.label}</label>
			<select
				id="{idPrefix}-{f.key}"
				value={display[f.key] ?? ''}
				onchange={(e) => setDisplay(f.key, (e.target as HTMLSelectElement).value)}
			>
				<option value="">Bawaan tema</option>
				{#each f.options as opt (opt.value)}
					<option value={opt.value}>{opt.label}</option>
				{/each}
			</select>
		</div>
	{/each}

	<div class="field">
		<span class="field-label" id="{idPrefix}-accent-label">Warna aksen section</span>
		<div class="accent-row" role="group" aria-labelledby="{idPrefix}-accent-label">
			<button
				type="button"
				class="chip-btn"
				class:active={accentValue === ''}
				aria-pressed={accentValue === ''}
				onclick={() => setDisplay('accent', '')}
			>
				Bawaan tema
			</button>
			{#each accents as a (a.key)}
				<button
					type="button"
					class="chip-btn"
					class:active={accentValue === a.key}
					aria-pressed={accentValue === a.key}
					onclick={() => setDisplay('accent', a.key)}
				>
					{#if a.hex}<span class="dot" style="background: {a.hex}" aria-hidden="true"></span>{/if}
					{a.label}
				</button>
			{/each}
			{#if !accentKnown}
				<span class="chip-btn invalid" aria-disabled="true">
					{ACCENT_LABELS[accentValue] ?? accentValue} — tidak tersedia di tema ini
				</span>
			{/if}
		</div>
		{#if !accentKnown}
			<p class="hint warn">
				Warna aksen “{ACCENT_LABELS[accentValue] ?? accentValue}” tidak didefinisikan tema
				undanganmu sekarang, jadi section ini belum bisa disimpan. Pilih warna aksen lain
				di atas.
			</p>
		{:else}
			<p class="hint">Hanya warna yang dikurasi tema ini yang bisa dipilih — kontrasnya sudah diuji saat tema dibuat.</p>
		{/if}
	</div>

	{#if showTitles}
		<div class="field">
			<label for="{idPrefix}-eyebrow">Teks kecil di atas judul (eyebrow)</label>
			<input
				id="{idPrefix}-eyebrow"
				type="text"
				value={eyebrow}
				maxlength={40}
				placeholder="cth. Mempelai"
				oninput={(e) => setText('eyebrow', (e.target as HTMLInputElement).value)}
			/>
			<p class="hint">Maks 40 karakter ({eyebrow.length}/40). Kosong = teks bawaan tema.</p>
		</div>
		<div class="field">
			<label for="{idPrefix}-heading">Judul section</label>
			<input
				id="{idPrefix}-heading"
				type="text"
				value={heading}
				maxlength={80}
				placeholder="cth. Dua Hati, Satu Tujuan"
				oninput={(e) => setText('heading', (e.target as HTMLInputElement).value)}
			/>
			<p class="hint">Maks 80 karakter ({heading.length}/80). Kosong = teks bawaan tema.</p>
		</div>
	{/if}

	<button
		class="btn btn-ghost btn-sm"
		type="button"
		onclick={resetDisplay}
		disabled={!hasOverrides}
	>
		Atur ulang tampilan
	</button>
	{#if hasOverrides}
		<span class="small muted">Menghapus semua pengaturan tampilan + teks judul section ini, kembali ke bawaan tema.</span>
	{/if}
</details>

<style>
	.display-group {
		border-top: 1px dashed var(--border);
		margin-top: 1rem;
		padding-top: 0.7rem;
	}
	.display-group summary {
		cursor: pointer;
		min-height: 44px;
		display: flex;
		align-items: center;
		gap: 0.6rem;
		font-weight: 700;
		color: var(--pinus);
	}
	.display-group .field {
		margin-bottom: 0.9rem;
	}
	.display-group select {
		width: 100%;
		min-height: 48px;
		padding: 0.65rem 0.85rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
	}
	.field-label {
		display: block;
		font-weight: 600;
		margin-bottom: 0.35rem;
	}
	.accent-row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.45rem;
	}
	.chip-btn {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		min-height: 44px;
		padding: 0.45rem 0.85rem;
		border-radius: var(--radius-chip);
		border: 1.5px solid var(--border);
		background: var(--surface);
		color: var(--ink-muted);
		font-weight: 700;
		cursor: pointer;
	}
	.chip-btn.active {
		background: var(--pinus);
		border-color: var(--pinus);
		color: #fff;
	}
	.chip-btn.invalid {
		border-style: dashed;
		border-color: var(--danger);
		color: var(--danger);
		cursor: not-allowed;
	}
	.dot {
		width: 16px;
		height: 16px;
		border-radius: 50%;
		border: 1px solid rgba(38, 34, 28, 0.35);
		flex: none;
	}
	.hint.warn {
		color: var(--danger);
	}
</style>
