<script lang="ts">
	import type { Ticket } from '$lib/types';

	interface Props {
		heldTickets: Ticket[];
		skippedTickets: Ticket[];
		busy: boolean;
		canResume: boolean;
		onResume: (ticketId: string) => void;
		onSkipHeld: (ticketId: string) => void;
		onRequeue: (ticketId: string) => void;
	}

	let {
		heldTickets,
		skippedTickets,
		busy,
		canResume,
		onResume,
		onSkipHeld,
		onRequeue
	}: Props = $props();
</script>

<div class="space-y-5">
	<section class="rounded-3xl border border-slate-800 bg-slate-900 p-6">
		<div class="mb-4 flex items-center justify-between">
			<h3 class="text-sm font-bold tracking-wider text-amber-300 uppercase">Antrean Ditunda (HOLD)</h3>
			<span class="rounded-full bg-amber-500/20 px-3 py-0.5 font-mono text-xs font-bold text-amber-300">
				{heldTickets.length}
			</span>
		</div>

		{#if heldTickets.length === 0}
			<p class="py-4 text-center text-sm text-slate-500">Tidak ada tiket berstatus HOLD.</p>
		{:else}
			<div class="space-y-2.5">
				{#each heldTickets as t (t.id)}
					<div class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-950 px-4 py-3">
						<div>
							<div class="font-mono text-lg font-black text-white">{t.ticket_number}</div>
							{#if t.hold_reason}
								<div class="text-xs text-slate-400">Alasan: {t.hold_reason}</div>
							{/if}
						</div>
						<div class="flex gap-2">
							<button
								type="button"
								disabled={busy || !canResume}
								onclick={() => onResume(t.id)}
								class="rounded-xl bg-sky-500 px-3.5 py-1.5 text-xs font-bold text-slate-950 hover:bg-sky-400 disabled:opacity-40"
							>
								Resume
							</button>
							<button
								type="button"
								disabled={busy}
								onclick={() => onSkipHeld(t.id)}
								class="rounded-xl border border-rose-500/40 px-3 py-1.5 text-xs font-bold text-rose-300 hover:bg-rose-500/15 disabled:opacity-40"
							>
								Skip
							</button>
						</div>
					</div>
				{/each}
			</div>
		{/if}
	</section>

	<section class="rounded-3xl border border-slate-800 bg-slate-900 p-6">
		<div class="mb-4 flex items-center justify-between">
			<h3 class="text-sm font-bold tracking-wider text-slate-400 uppercase">Terlewat (SKIPPED)</h3>
			<span class="rounded-full bg-slate-800 px-3 py-0.5 font-mono text-xs font-bold text-slate-300">
				{skippedTickets.length}
			</span>
		</div>

		{#if skippedTickets.length === 0}
			<p class="py-4 text-center text-sm text-slate-500">Tidak ada tiket terlewat.</p>
		{:else}
			<div class="space-y-2.5">
				{#each skippedTickets as t (t.id)}
					<div class="flex items-center justify-between rounded-2xl border border-slate-800 bg-slate-950 px-4 py-3">
						<span class="font-mono text-lg font-black text-white">{t.ticket_number}</span>
						<button
							type="button"
							disabled={busy}
							onclick={() => onRequeue(t.id)}
							class="rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-3.5 py-1.5 text-xs font-bold text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-40"
						>
							Requeue
						</button>
					</div>
				{/each}
			</div>
		{/if}
	</section>
</div>
