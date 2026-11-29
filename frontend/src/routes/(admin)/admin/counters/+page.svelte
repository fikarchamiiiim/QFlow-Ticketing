<script lang="ts">
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import type { Counter, CounterStatus, Service } from '$lib/types';

	let counters = $state<Counter[]>([]);
	let services = $state<Service[]>([]);
	let code = $state('');
	let name = $state('');
	let selectedServiceIds = $state<string[]>([]);
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);

	const serviceNameMap = $derived(new Map(services.map((s) => [s.id, `${s.name} (${s.prefix})`])));

	async function loadData() {
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		const [cnts, svcs] = await Promise.all([
			apiFetch<Counter[]>(`/branches/${branchId}/counters`),
			apiFetch<Service[]>(`/branches/${branchId}/services`)
		]);
		counters = cnts;
		services = svcs;
	}

	function toggleServiceSelection(id: string) {
		if (selectedServiceIds.includes(id)) {
			selectedServiceIds = selectedServiceIds.filter((s) => s !== id);
		} else {
			selectedServiceIds = [...selectedServiceIds, id];
		}
	}

	async function createCounter(e: SubmitEvent) {
		e.preventDefault();
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		busy = true;
		errorMsg = null;
		try {
			await apiFetch<Counter>(`/branches/${branchId}/counters`, {
				method: 'POST',
				body: {
					code,
					name,
					status: 'OPEN',
					service_ids: selectedServiceIds
				}
			});
			code = '';
			name = '';
			selectedServiceIds = [];
			await loadData();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal membuat loket.';
		} finally {
			busy = false;
		}
	}

	async function updateCounterStatus(c: Counter, status: CounterStatus) {
		busy = true;
		errorMsg = null;
		try {
			await apiFetch(`/counters/${c.id}`, { method: 'PATCH', body: { status } });
			await loadData();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal memperbarui status loket.';
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		if (adminStore.selectedBranchId) {
			void loadData();
		}
	});
</script>

<div class="space-y-6">
	<div>
		<h2 class="text-xl font-bold text-white">Manajemen Loket & Mapping Layanan</h2>
		<p class="text-xs text-slate-400">Setiap loket dapat melayani satu atau beberapa layanan sekaligus.</p>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{errorMsg}</div>
	{/if}

	<form onsubmit={createCounter} class="space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-5">
		<div class="grid gap-3 sm:grid-cols-3">
			<input
				type="text"
				required
				bind:value={code}
				placeholder="Kode Loket (mis. C4)"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white uppercase focus:border-emerald-500 focus:outline-none"
			/>
			<input
				type="text"
				required
				bind:value={name}
				placeholder="Nama Loket (mis. Loket 4 - Lab)"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
			/>
			<button
				type="submit"
				disabled={busy}
				class="rounded-xl bg-emerald-500 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
			>
				+ Tambah Loket
			</button>
		</div>

		<div class="flex flex-wrap gap-2">
			{#each services as svc (svc.id)}
				<button
					type="button"
					onclick={() => toggleServiceSelection(svc.id)}
					class={`rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
						selectedServiceIds.includes(svc.id)
							? 'border-emerald-400 bg-emerald-500/20 text-emerald-200'
							: 'border-slate-700 bg-slate-950 text-slate-400 hover:border-slate-500'
					}`}
				>
					{svc.prefix} — {svc.name}
				</button>
			{/each}
		</div>
	</form>

	<div class="overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900">
		<table class="w-full text-left text-sm">
			<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
				<tr>
					<th class="px-5 py-3">Kode</th>
					<th class="px-5 py-3">Nama Loket</th>
					<th class="px-5 py-3">Layanan Terhubung</th>
					<th class="px-5 py-3">Status</th>
					<th class="px-5 py-3 text-right">Ubah Status</th>
				</tr>
			</thead>
			<tbody class="divide-y divide-slate-800">
				{#each counters as c (c.id)}
					<tr>
						<td class="px-5 py-3.5 font-mono font-bold text-emerald-300">{c.code}</td>
						<td class="px-5 py-3.5 font-semibold text-white">{c.name}</td>
						<td class="px-5 py-3.5">
							<div class="flex flex-wrap gap-1.5">
								{#each c.service_ids as sid (sid)}
									<span class="rounded-lg bg-slate-800 px-2 py-0.5 text-xs text-slate-200">
										{serviceNameMap.get(sid) ?? sid}
									</span>
								{/each}
							</div>
						</td>
						<td class="px-5 py-3.5">
							<span
								class={`rounded-full px-2.5 py-0.5 text-xs font-bold ${
									c.status === 'OPEN'
										? 'bg-emerald-500/20 text-emerald-300'
										: c.status === 'PAUSED'
											? 'bg-amber-500/20 text-amber-300'
											: 'bg-rose-500/20 text-rose-300'
								}`}
							>
								{c.status}
							</span>
						</td>
						<td class="px-5 py-3.5 text-right">
							<div class="inline-flex gap-1.5">
								{#each ['OPEN', 'PAUSED', 'CLOSED'] as st (st)}
									<button
										type="button"
										disabled={busy || c.status === st}
										onclick={() => updateCounterStatus(c, st as CounterStatus)}
										class="rounded-lg border border-slate-700 px-2.5 py-1 text-[11px] font-semibold text-slate-300 hover:border-slate-500 disabled:opacity-40"
									>
										{st}
									</button>
								{/each}
							</div>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
