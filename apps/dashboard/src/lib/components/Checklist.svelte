<script lang="ts">
	// Checklist onboarding 5 langkah — pahlawan Beranda (design-direction §3).
	// Status dihitung dari keadaan nyata yang tersedia; langkah yang
	// endpoint-nya belum ada ditandai JUJUR "Belum terhubung", bukan dicentang
	// palsu dan bukan disembunyikan.

	export type StepState = 'done' | 'current' | 'todo' | 'unlinked';

	export interface Step {
		title: string;
		desc: string;
		state: StepState;
		href?: string;
	}

	interface Props {
		steps: Step[];
	}

	let { steps }: Props = $props();

	const doneCount = $derived(steps.filter((s) => s.state === 'done').length);

	function stateLabel(s: StepState): string {
		if (s === 'done') return 'Selesai';
		if (s === 'current') return 'Langkah berikutnya';
		if (s === 'unlinked') return 'Belum terhubung';
		return 'Belum';
	}
	function stateChip(s: StepState): string {
		if (s === 'done') return 'chip-green';
		if (s === 'current') return 'chip-gold';
		if (s === 'unlinked') return 'chip-grey';
		return 'chip-grey';
	}
</script>

<section class="card checklist" aria-labelledby="checklist-title">
	<div class="checklist-head">
		<div>
			<h2 id="checklist-title">Persiapan undanganmu</h2>
			<p class="muted small">{doneCount} dari {steps.length} langkah selesai</p>
		</div>
		<span class="progress-num num" aria-hidden="true">{doneCount}/{steps.length}</span>
	</div>
	<div class="progress" role="progressbar" aria-valuenow={doneCount} aria-valuemin={0} aria-valuemax={steps.length} aria-label="Kemajuan persiapan">
		<div class="progress-fill" style="width: {(doneCount / steps.length) * 100}%"></div>
	</div>
	<ol>
		{#each steps as step, i (step.title)}
			<li class="step step-{step.state}">
				<span class="step-num" aria-hidden="true">
					{#if step.state === 'done'}✓{:else}{i + 1}{/if}
				</span>
				<div class="step-body">
					<p class="step-title">
						{#if step.href && step.state !== 'done'}
							<a href={step.href}>{step.title}</a>
						{:else}
							{step.title}
						{/if}
					</p>
					<p class="step-desc">{step.desc}</p>
				</div>
				<span class="chip {stateChip(step.state)}">{stateLabel(step.state)}</span>
			</li>
		{/each}
	</ol>
	{#if doneCount === steps.length}
		<p class="all-done">Semua siap. Tinggal sebar undanganmu.</p>
	{/if}
</section>

<style>
	.checklist-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 1rem;
	}
	.checklist-head h2 {
		margin-bottom: 0.15rem;
	}
	.progress-num {
		font-family: var(--font-display);
		font-size: 1.5rem;
		font-weight: 700;
		color: var(--pinus);
	}
	.progress {
		height: 8px;
		background: var(--krem-soft);
		border-radius: 999px;
		overflow: hidden;
		margin: 0.6rem 0 1rem;
	}
	.progress-fill {
		height: 100%;
		background: var(--pinus);
		border-radius: 999px;
		transition: width 0.4s ease;
	}
	ol {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.step {
		display: flex;
		align-items: flex-start;
		gap: 0.8rem;
		padding: 0.7rem 0;
		border-top: 1px solid var(--border);
	}
	.step-num {
		flex-shrink: 0;
		width: 32px;
		height: 32px;
		border-radius: 50%;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		font-weight: 800;
		font-size: 0.9rem;
		background: var(--krem-soft);
		color: var(--ink-muted);
		margin-top: 2px;
	}
	.step-done .step-num {
		background: var(--pinus);
		color: #fff;
	}
	.step-current .step-num {
		background: var(--emas);
		color: var(--pinus-dark);
	}
	.step-body {
		flex: 1;
		min-width: 0;
	}
	.step-title {
		font-weight: 700;
		margin: 0 0 0.1rem;
	}
	.step-title a {
		color: var(--ink);
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.step-desc {
		font-size: 0.9rem;
		color: var(--ink-muted);
		margin: 0;
	}
	.step .chip {
		flex-shrink: 0;
		margin-top: 3px;
	}
	.step-unlinked {
		opacity: 0.85;
	}
	.all-done {
		margin: 0.9rem 0 0;
		font-weight: 700;
		color: var(--pinus);
	}
</style>
