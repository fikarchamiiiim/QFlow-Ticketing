<script lang="ts">
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import type { Service } from '$lib/types';

	let services = $state<Service[]>([]);
	let code = $state('');
	let name = $state('');
	let prefix = $state('');
	let openTime = $state('07:00');
	let closeTime = $state('21:00');
	let avgSeconds = $state(300);
	let ratioLimit = $state(2);
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);

	async function loadServices() {
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		services = await apiFetch<Service[]>(`/branches/${branchId}/services`);
	}

	async function createService(e: SubmitEvent) {
		e.preventDefault();
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		busy = true;
		errorMsg = null;
		try {
			await apiFetch<Service>(`/branches/${branchId}/services`, {
				method: 'POST',
				body: {
					code,
					name,
					prefix,
					open_time: openTime,
					close_time: closeTime,
					avg_service_seconds: Number(avgSeconds),
					priority_ratio_limit: Number(ratioLimit)
				}
			});
			code = '';
			name = '';
			prefix = '';
			await loadServices();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal menambah layanan.';
		} finally {
			busy = false;
		}
	}

	async function toggleService(svc: Service) {
		busy = true;
		errorMsg = null;
		try {
			if (svc.is_active) {
				await apiFetch(`/services/${svc.id}`, { method: 'DELETE' });
			} else {
				await apiFetch(`/services/${svc.id}`, { method: 'PATCH', body: { is_active: true } });
			}
			await loadServices();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal mengubah status layanan.';
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		if (adminStore.selectedBranchId) {
			void loadServices();
		}
	});
</script>

<div class="space-y-6">
	<div>
		<h2 class="text-xl font-bold text-white">Manajemen Layanan / Poli</h2>
		<p class="text-xs text-slate-400">Atur prefix nomor antrean, jam buka-tutup, dan rasio prioritas 2:1.</p>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{errorMsg}</div>
	{/if}

	<form onsubmit={createService} class="grid gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-5 sm:grid-cols-4">
		<input
			type="text"
			required
			bind:value={code}
			placeholder="Kode (mis. POLI_MATA)"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white uppercase focus:border-emerald-500 focus:outline-none"
		/>
		<input
			type="text"
			required
			bind:value={name}
			placeholder="Nama Layanan"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		/>
		<input
			type="text"
			required
			maxlength="5"
			bind:value={prefix}
			placeholder="Prefix (mis. M)"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white uppercase focus:border-emerald-500 focus:outline-none"
		/>
		<div class="flex items-center gap-2">
			<input type="time" bind:value={openTime} class="w-full rounded-xl border border-slate-700 bg-slate-950 px-2 py-2 text-sm text-white" />
			<span class="text-slate-500">-</span>
			<input type="time" bind:value={closeTime} class="w-full rounded-xl border border-slate-700 bg-slate-950 px-2 py-2 text-sm text-white" />
		</div>
		<div class="flex items-center gap-2 text-xs text-slate-400">
			<span>Avg (s):</span>
			<input type="number" min="30" bind:value={avgSeconds} class="w-20 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-white" />
		</div>
		<div class="flex items-center gap-2 text-xs text-slate-400">
			<span>Rasio Prioritas:</span>
			<input type="number" min="1" bind:value={ratioLimit} class="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-white" />
		</div>
		<div class="sm:col-span-2 flex justify-end">
			<button
				type="submit"
				disabled={busy}
				class="rounded-xl bg-emerald-500 px-5 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
			>
				+ Tambah Layanan
			</button>
		</div>
	</form>

	<div class="overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900">
		<table class="w-full text-left text-sm">
			<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
				<tr>
					<th class="px-5 py-3">Prefix</th>
					<th class="px-5 py-3">Layanan</th>
					<th class="px-5 py-3">Jam Operasional</th>
					<th class="px-5 py-3">Avg / Rasio</th>
					<th class="px-5 py-3">Status</th>
					<th class="px-5 py-3 text-right">Aksi</th>
				</tr>
			</thead>
			<tbody class="divide-y divide-slate-800">
				{#each services as svc (svc.id)}
					<tr>
						<td class="px-5 py-3.5 font-mono text-base font-black text-emerald-300">{svc.prefix}</td>
						<td class="px-5 py-3.5">
							<div class="font-semibold text-white">{svc.name}</div>
							<div class="font-mono text-xs text-slate-400">{svc.code}</div>
						</td>
						<td class="px-5 py-3.5 font-mono text-xs text-slate-300">
							{svc.open_time.slice(0, 5)} – {svc.close_time.slice(0, 5)}
						</td>
						<td class="px-5 py-3.5 text-xs text-slate-300">
							{svc.avg_service_seconds}s &bull; {svc.priority_ratio_limit}:1
						</td>
						<td class="px-5 py-3.5">
							<span class={`rounded-full px-2.5 py-0.5 text-xs font-bold ${svc.is_active ? 'bg-emerald-500/20 text-emerald-300' : 'bg-rose-500/20 text-rose-300'}`}>
								{svc.is_active ? 'ACTIVE' : 'DISABLED'}
							</span>
						</td>
						<td class="px-5 py-3.5 text-right">
							<button
								type="button"
								disabled={busy}
								onclick={() => toggleService(svc)}
								class="rounded-lg border border-slate-700 px-3 py-1 text-xs font-semibold text-slate-200 hover:border-slate-500"
							>
								{svc.is_active ? 'Nonaktifkan' : 'Aktifkan'}
							</button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
