<script lang="ts">
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import { authStore } from '$lib/stores/auth.svelte';
	import type { Branch } from '$lib/types';

	let code = $state('');
	let name = $state('');
	let address = $state('');
	let timezone = $state('Asia/Jakarta');
	let maxRecall = $state(3);
	let cooldownSec = $state(10);
	let requeueGrace = $state(60);

	let busy = $state(false);
	let errorMsg = $state<string | null>(null);
	let successMsg = $state<string | null>(null);

	async function createBranch(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errorMsg = null;
		successMsg = null;
		try {
			await apiFetch<Branch>('/branches', {
				method: 'POST',
				body: {
					code,
					name,
					address,
					timezone,
					max_recall: Number(maxRecall),
					recall_cooldown_seconds: Number(cooldownSec),
					requeue_grace_minutes: Number(requeueGrace)
				}
			});
			code = '';
			name = '';
			address = '';
			await adminStore.loadBranches();
			successMsg = 'Cabang baru berhasil ditambahkan.';
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal menambah cabang.';
		} finally {
			busy = false;
		}
	}

	async function toggleBranchActive(branch: Branch) {
		busy = true;
		errorMsg = null;
		try {
			await apiFetch<Branch>(`/branches/${branch.id}`, {
				method: 'PATCH',
				body: { is_active: !branch.is_active }
			});
			await adminStore.loadBranches();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal memperbarui cabang.';
		} finally {
			busy = false;
		}
	}
</script>

<div class="space-y-6">
	<div>
		<h2 class="text-xl font-bold text-white">Manajemen Cabang (Branches)</h2>
		<p class="text-xs text-slate-400">Kelola lokasi cabang, zona waktu, dan kebijakan antrean.</p>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{errorMsg}</div>
	{/if}
	{#if successMsg}
		<div class="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200">{successMsg}</div>
	{/if}

	{#if authStore.user?.role === 'super_admin'}
		<form onsubmit={createBranch} class="grid gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-5 sm:grid-cols-4">
			<input
				type="text"
				required
				bind:value={code}
				placeholder="Kode (mis. RS-BDG)"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white uppercase focus:border-emerald-500 focus:outline-none"
			/>
			<input
				type="text"
				required
				bind:value={name}
				placeholder="Nama Cabang"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
			/>
			<input
				type="text"
				bind:value={address}
				placeholder="Alamat"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
			/>
			<input
				type="text"
				bind:value={timezone}
				placeholder="Timezone"
				class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
			/>
			<div class="flex items-center gap-2 text-xs text-slate-400">
				<span>Max Recall:</span>
				<input type="number" min="1" bind:value={maxRecall} class="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-white" />
			</div>
			<div class="flex items-center gap-2 text-xs text-slate-400">
				<span>Cooldown (s):</span>
				<input type="number" min="0" bind:value={cooldownSec} class="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-white" />
			</div>
			<div class="flex items-center gap-2 text-xs text-slate-400">
				<span>Grace (m):</span>
				<input type="number" min="1" bind:value={requeueGrace} class="w-16 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-white" />
			</div>
			<button
				type="submit"
				disabled={busy}
				class="rounded-xl bg-emerald-500 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
			>
				+ Tambah Cabang
			</button>
		</form>
	{/if}

	<div class="overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900">
		<table class="w-full text-left text-sm">
			<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
				<tr>
					<th class="px-5 py-3">Kode</th>
					<th class="px-5 py-3">Nama</th>
					<th class="px-5 py-3">Timezone</th>
					<th class="px-5 py-3">Recall / Grace</th>
					<th class="px-5 py-3">Status</th>
					<th class="px-5 py-3 text-right">Aksi</th>
				</tr>
			</thead>
			<tbody class="divide-y divide-slate-800">
				{#each adminStore.branches as b (b.id)}
					<tr>
						<td class="px-5 py-3.5 font-mono font-bold text-emerald-300">{b.code}</td>
						<td class="px-5 py-3.5">
							<div class="font-semibold text-white">{b.name}</div>
							<div class="text-xs text-slate-400">{b.address}</div>
						</td>
						<td class="px-5 py-3.5 font-mono text-xs text-slate-300">{b.timezone}</td>
						<td class="px-5 py-3.5 text-xs text-slate-300">
							max {b.max_recall}x ({b.recall_cooldown_seconds}s) / {b.requeue_grace_minutes}m
						</td>
						<td class="px-5 py-3.5">
							<span class={`rounded-full px-2.5 py-0.5 text-xs font-bold ${b.is_active ? 'bg-emerald-500/20 text-emerald-300' : 'bg-rose-500/20 text-rose-300'}`}>
								{b.is_active ? 'ACTIVE' : 'INACTIVE'}
							</span>
						</td>
						<td class="px-5 py-3.5 text-right">
							<button
								type="button"
								disabled={busy}
								onclick={() => toggleBranchActive(b)}
								class="rounded-lg border border-slate-700 px-3 py-1 text-xs font-semibold text-slate-200 hover:border-slate-500"
							>
								{b.is_active ? 'Nonaktifkan' : 'Aktifkan'}
							</button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
