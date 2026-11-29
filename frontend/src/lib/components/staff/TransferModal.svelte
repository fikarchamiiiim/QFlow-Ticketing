<script lang="ts">
	import type { Service, TicketPriority } from '$lib/types';

	interface Props {
		open: boolean;
		currentServiceId: string;
		defaultPriority: TicketPriority;
		services: Service[];
		busy: boolean;
		onClose: () => void;
		onConfirm: (targetServiceId: string, priority: TicketPriority) => void;
	}

	let {
		open,
		currentServiceId,
		defaultPriority,
		services,
		busy,
		onClose,
		onConfirm
	}: Props = $props();

	const availableTargets = $derived(services.filter((s) => s.id !== currentServiceId && s.is_active));

	let targetServiceId = $state('');
	let priority = $state<TicketPriority>('REGULAR');

	$effect(() => {
		if (open) {
			priority = defaultPriority;
			targetServiceId = availableTargets[0]?.id ?? '';
		}
	});

	function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (!targetServiceId) return;
		onConfirm(targetServiceId, priority);
	}
</script>

{#if open}
	<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4 backdrop-blur-sm">
		<div class="w-full max-w-md rounded-3xl border border-slate-700 bg-slate-900 p-6 shadow-2xl">
			<h3 class="text-xl font-bold text-white">Transfer ke Layanan Lain</h3>
			<p class="mt-1 text-xs text-slate-400">
				Pengunjung tetap menggunakan QR Code yang sama untuk melacak tahap layanan berikutnya.
			</p>

			<form onsubmit={handleSubmit} class="mt-5 space-y-4">
				<div>
					<label for="target-svc" class="mb-1.5 block text-xs font-semibold text-slate-300 uppercase">
						Layanan Tujuan
					</label>
					<select
						id="target-svc"
						bind:value={targetServiceId}
						required
						class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-emerald-500 focus:outline-none"
					>
						{#each availableTargets as svc (svc.id)}
							<option value={svc.id}>{svc.name} ({svc.prefix})</option>
						{/each}
					</select>
				</div>

				<div>
					<label for="target-prio" class="mb-1.5 block text-xs font-semibold text-slate-300 uppercase">
						Prioritas
					</label>
					<select
						id="target-prio"
						bind:value={priority}
						class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 py-2.5 text-sm text-white focus:border-emerald-500 focus:outline-none"
					>
						<option value="REGULAR">REGULAR</option>
						<option value="PRIORITY">PRIORITY</option>
						<option value="EMERGENCY">EMERGENCY</option>
					</select>
				</div>

				<div class="flex gap-3 pt-2">
					<button
						type="button"
						onclick={onClose}
						class="flex-1 rounded-xl border border-slate-700 px-4 py-2.5 text-sm font-semibold text-slate-300 hover:bg-slate-800"
					>
						Batal
					</button>
					<button
						type="submit"
						disabled={busy || !targetServiceId}
						class="flex-1 rounded-xl bg-violet-500 px-4 py-2.5 text-sm font-bold text-white hover:bg-violet-400 disabled:opacity-50"
					>
						{busy ? 'Memproses...' : 'Konfirmasi Transfer'}
					</button>
				</div>
			</form>
		</div>
	</div>
{/if}
