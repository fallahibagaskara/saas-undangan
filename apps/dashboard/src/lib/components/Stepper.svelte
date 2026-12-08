<!-- Stepper angka − / isian / + — jalur presisi yang ramah HP untuk nilai
     persen (design/editor-evolution.md §4.3: tidak ada aksi yang hanya
     bisa lewat seret). Tombol melangkah `step` (bawaan 5); isian langsung
     menerima angka apa pun dan dijepit ke [min, max] saat diubah. -->
<script lang="ts">
	interface Props {
		label: string;
		value: number;
		min: number;
		max: number;
		step?: number;
		/** Akhiran satuan yang ditampilkan di label (bawaan "%"). */
		unit?: string;
		onSet: (value: number) => void;
	}
	let { label, value, min, max, step = 5, unit = '%', onSet }: Props = $props();

	function clamp(v: number): number {
		if (!Number.isFinite(v)) return min;
		return Math.min(max, Math.max(min, v));
	}
	function onInput(e: Event) {
		const raw = (e.currentTarget as HTMLInputElement).value;
		if (raw === '') return;
		onSet(clamp(Number(raw)));
	}
</script>

<div class="stepper">
	<span class="stepper-label">{label}{unit ? ` (${unit})` : ''}</span>
	<div class="stepper-ctrl">
		<button
			type="button"
			class="step-btn"
			aria-label="Kurangi {label}"
			disabled={value <= min}
			onclick={() => onSet(clamp(value - step))}>−</button
		>
		<input
			type="number"
			{min}
			{max}
			{step}
			{value}
			aria-label={label}
			onchange={onInput}
		/>
		<button
			type="button"
			class="step-btn"
			aria-label="Tambah {label}"
			disabled={value >= max}
			onclick={() => onSet(clamp(value + step))}>+</button
		>
	</div>
</div>

<style>
	.stepper {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
	}
	.stepper-label {
		font-size: 0.85rem;
		font-weight: 600;
	}
	.stepper-ctrl {
		display: flex;
		align-items: stretch;
		gap: 0.35rem;
	}
	.step-btn {
		width: 44px;
		min-height: 44px;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: var(--surface);
		font-size: 1.15rem;
		font-weight: 700;
		cursor: pointer;
		flex: none;
	}
	.step-btn:disabled {
		opacity: 0.4;
		cursor: default;
	}
	.stepper input[type='number'] {
		width: 76px;
		min-height: 44px;
		padding: 0.5rem 0.6rem;
		border: 1.5px solid var(--border);
		border-radius: var(--radius-btn);
		background: #fff;
		text-align: center;
	}
</style>
