<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import type { Counter, CounterStatus, Ticket } from '$lib/types';

	interface Props {
		counter: Counter | null;
		ticket: Ticket | null;
		busy: boolean;
		onToggleStatus: (status: CounterStatus) => void;
		onCallNext: () => void;
		onRecall: () => void;
		onServe: () => void;
		onHold: (reason: string) => void;
		onSkip: () => void;
		onComplete: () => void;
		onOpenTransfer: () => void;
	}

	let {
		counter,
		ticket,
		busy,
		onToggleStatus,
		onCallNext,
		onRecall,
		onServe,
		onHold,
		onSkip,
		onComplete,
		onOpenTransfer
	}: Props = $props();

	let holdReason = $state('');
	let showHoldInput = $state(false);
	let elapsedSec = $state(0);
	let timer: ReturnType<typeof setInterval> | null = null;

	function updateElapsed() {
		if (!ticket || ticket.status !== 'SERVING') {
			elapsedSec = 0;
			return;
		}
		const baseStr = ticket.resumed_at ?? ticket.serving_started_at ?? ticket.called_at;
		if (!baseStr) {
			elapsedSec = 0;
			return;
		}
		const diff = Math.max(0, Math.floor((Date.now() - new Date(baseStr).getTime()) / 1000));
		elapsedSec = diff;
	}

	function formatTimer(sec: number): string {
		const m = Math.floor(sec / 60);
		const s = sec % 60;
		return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
	}

	$effect(() => {
		// Recompute immediately whenever active ticket changes
		void ticket?.id;
		void ticket?.status;
		updateElapsed();
	});

	onMount(() => {
		updateElapsed();
		timer = setInterval(updateElapsed, 1000);
	});

	onDestroy(() => {
		if (timer) clearInterval(timer);
	});

	function submitHold() {
		onHold(holdReason);
		holdReason = '';
		showHoldInput = false;
	}
</script>

<section class="rounded-3xl border border-slate-800 bg-slate-900 p-6">
	<div class="mb-5 flex flex-wrap items-center justify-between gap-3 border-b border-slate-800 pb-4">
		<div>
			<div class="text-xs font-semibold tracking-wider text-slate-400 uppercase">Loket Aktif</div>
			<h2 class="text-xl font-extrabold text-white">
				{counter ? `${counter.name} (${counter.code})` : 'Pilih Loket'}
			</h2>
		</div>

		{#if counter}
			<div class="flex items-center gap-2">
				{#each ['OPEN', 'PAUSED', 'CLOSED'] as st (st)}
					<button
						type="button"
						disabled={busy}
						onclick={() => onToggleStatus(st as CounterStatus)}
						class={`rounded-xl px-3.5 py-1.5 text-xs font-bold transition ${
							counter.status === st
								? st === 'OPEN'
									? 'bg-emerald-500 text-slate-950'
									: st === 'PAUSED'
										? 'bg-amber-400 text-slate-950'
										: 'bg-rose-500 text-white'
								: 'border border-slate-700 bg-slate-950 text-slate-300 hover:border-slate-500'
						}`}
					>
						{st}
					</button>
				{/each}
			</div>
		{/if}
	</div>

	{#if !counter}
		<div class="py-12 text-center text-slate-400">Belum ada loket yang dipilih.</div>
	{:else if !ticket}
		<div class="flex flex-col items-center justify-center rounded-2xl border border-dashed border-slate-700 bg-slate-950/60 py-12 text-center">
			<div class="text-sm text-slate-400">Loket sedang idle</div>
			<div class="mt-1 font-mono text-4xl font-black text-slate-600">---</div>
			<button
				type="button"
				disabled={busy || counter.status !== 'OPEN'}
				onclick={onCallNext}
				class="mt-6 rounded-2xl bg-emerald-500 px-8 py-4 text-base font-extrabold text-slate-950 transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:opacity-40"
			>
				Call Next [N]
			</button>
			{#if counter.status !== 'OPEN'}
				<p class="mt-2 text-xs text-amber-400">Ubah status loket ke OPEN untuk memanggil antrean.</p>
			{/if}
		</div>
	{:else}
		<div class="rounded-2xl border border-slate-800 bg-slate-950 p-6">
			<div class="flex flex-wrap items-center justify-between gap-4">
				<div>
					<div class="flex items-center gap-2">
						<span class="rounded-full bg-emerald-500/20 px-3 py-0.5 text-xs font-bold text-emerald-300">
							{ticket.status}
						</span>
						<span class="rounded-full bg-slate-800 px-3 py-0.5 text-xs font-semibold text-slate-300">
							{ticket.priority}
						</span>
						<span class="text-xs text-slate-400">Recall: {ticket.recall_count}</span>
					</div>
					<div class="mt-2 font-mono text-6xl font-black text-white">{ticket.ticket_number}</div>
				</div>

				{#if ticket.status === 'SERVING'}
					<div class="rounded-2xl border border-sky-500/30 bg-sky-500/10 px-5 py-3 text-right">
						<div class="text-[11px] font-semibold tracking-wider text-sky-300 uppercase">Durasi Layanan</div>
						<div class="font-mono text-3xl font-black text-white">{formatTimer(elapsedSec)}</div>
					</div>
				{/if}
			</div>

			<div class="mt-6 flex flex-wrap gap-3">
				{#if ticket.status === 'CALLED'}
					<button
						type="button"
						disabled={busy}
						onclick={onServe}
						class="flex-1 rounded-xl bg-sky-500 px-5 py-3.5 text-sm font-extrabold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
					>
						Start Serving [S]
					</button>
					<button
						type="button"
						disabled={busy}
						onclick={onRecall}
						class="rounded-xl border border-amber-500/50 bg-amber-500/15 px-5 py-3.5 text-sm font-bold text-amber-300 hover:bg-amber-500/25 disabled:opacity-50"
					>
						Recall [R]
					</button>
					<button
						type="button"
						disabled={busy}
						onclick={onSkip}
						class="rounded-xl border border-rose-500/50 bg-rose-500/15 px-5 py-3.5 text-sm font-bold text-rose-300 hover:bg-rose-500/25 disabled:opacity-50"
					>
						Skip (No-Show)
					</button>
				{:else if ticket.status === 'SERVING'}
					<button
						type="button"
						disabled={busy}
						onclick={onComplete}
						class="flex-1 rounded-xl bg-emerald-500 px-5 py-3.5 text-sm font-extrabold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
					>
						Complete [C]
					</button>
					<button
						type="button"
						disabled={busy}
						onclick={onOpenTransfer}
						class="rounded-xl border border-violet-500/50 bg-violet-500/15 px-5 py-3.5 text-sm font-bold text-violet-300 hover:bg-violet-500/25 disabled:opacity-50"
					>
						Transfer Poli [T]
					</button>
					<button
						type="button"
						disabled={busy}
						onclick={() => (showHoldInput = !showHoldInput)}
						class="rounded-xl border border-amber-500/50 bg-amber-500/15 px-5 py-3.5 text-sm font-bold text-amber-300 hover:bg-amber-500/25 disabled:opacity-50"
					>
						Hold
					</button>
				{/if}
			</div>

			{#if showHoldInput && ticket.status === 'SERVING'}
				<div class="mt-4 flex gap-2 border-t border-slate-800 pt-4">
					<input
						type="text"
						bind:value={holdReason}
						placeholder="Alasan hold (opsional, misal: ambil berkas)"
						class="flex-1 rounded-xl border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-amber-400 focus:outline-none"
					/>
					<button
						type="button"
						disabled={busy}
						onclick={submitHold}
						class="rounded-xl bg-amber-400 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-amber-300"
					>
						Simpan Hold
					</button>
				</div>
			{/if}
		</div>
	{/if}
</section>
