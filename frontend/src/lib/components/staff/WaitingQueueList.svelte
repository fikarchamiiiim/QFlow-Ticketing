<script lang="ts">
	import type { Service, Ticket } from '$lib/types';

	interface Props {
		tickets: Ticket[];
		services: Service[];
	}

	let { tickets, services }: Props = $props();

	const svcNameMap = $derived(new Map(services.map((s) => [s.id, s.name])));

	function priorityStyle(priority: string): string {
		switch (priority) {
			case 'EMERGENCY':
				return 'bg-rose-500/20 text-rose-300 border-rose-500/40';
			case 'PRIORITY':
				return 'bg-amber-500/20 text-amber-300 border-amber-500/40';
			default:
				return 'bg-slate-800 text-slate-300 border-slate-700';
		}
	}
</script>

<section class="rounded-3xl border border-slate-800 bg-slate-900 p-6">
	<div class="mb-4 flex items-center justify-between">
		<h3 class="text-sm font-bold tracking-wider text-slate-300 uppercase">Antrean Menunggu (WAITING)</h3>
		<span class="rounded-full bg-emerald-500/15 px-3 py-0.5 font-mono text-xs font-bold text-emerald-300">
			{tickets.length}
		</span>
	</div>

	{#if tickets.length === 0}
		<p class="py-6 text-center text-sm text-slate-500">Tidak ada antrean menunggu untuk loket ini.</p>
	{:else}
		<div class="max-h-80 space-y-2.5 overflow-y-auto pr-1">
			{#each tickets as t (t.id)}
				<div class="flex items-center justify-between rounded-2xl border border-slate-800 bg-slate-950 px-4 py-3">
					<div class="flex items-center gap-3">
						<span class="font-mono text-xl font-black text-white">{t.ticket_number}</span>
						<span class="text-xs text-slate-400">{svcNameMap.get(t.service_id) ?? 'Layanan'}</span>
					</div>
					<span class={`rounded-full border px-2.5 py-0.5 text-[11px] font-bold ${priorityStyle(t.priority)}`}>
						{t.priority}
					</span>
				</div>
			{/each}
		</div>
	{/if}
</section>
