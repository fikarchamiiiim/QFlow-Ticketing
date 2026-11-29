<script lang="ts">
	import { APIClientError, apiFetch, getAccessToken, getAPIBaseURL } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import type { AnalyticsSummary } from '$lib/types';

	const today = new Date().toISOString().slice(0, 10);
	let fromDate = $state(today);
	let toDate = $state(today);
	let summary = $state<AnalyticsSummary | null>(null);
	let loading = $state(false);
	let exporting = $state(false);
	let errorMsg = $state<string | null>(null);

	const maxHourCount = $derived.by(() => {
		const vals = summary?.hourly_distribution.map((h) => h.count) ?? [0];
		return Math.max(1, ...vals);
	});

	async function fetchSummary() {
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		loading = true;
		errorMsg = null;
		try {
			const qs = new URLSearchParams({ from: fromDate, to: toDate }).toString();
			summary = await apiFetch<AnalyticsSummary>(`/branches/${branchId}/analytics/summary?${qs}`);
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal memuat data analitik.';
		} finally {
			loading = false;
		}
	}

	async function exportCSV() {
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		exporting = true;
		errorMsg = null;
		try {
			const qs = new URLSearchParams({ from: fromDate, to: toDate }).toString();
			const token = getAccessToken();
			const res = await fetch(`${getAPIBaseURL()}/branches/${branchId}/analytics/export?${qs}`, {
				headers: token ? { Authorization: `Bearer ${token}` } : {},
				credentials: 'include'
			});
			if (!res.ok) {
				throw new Error(`Export gagal (${res.status})`);
			}
			const blob = await res.blob();
			const url = URL.createObjectURL(blob);
			const a = document.createElement('a');
			a.href = url;
			a.download = `qflow-analytics-${adminStore.selectedBranch?.code ?? branchId}-${fromDate}.csv`;
			a.click();
			URL.revokeObjectURL(url);
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : 'Gagal mengunduh CSV.';
		} finally {
			exporting = false;
		}
	}

	function formatDuration(sec: number): string {
		if (sec < 60) return `${sec} dtk`;
		const m = Math.floor(sec / 60);
		const s = sec % 60;
		return s > 0 ? `${m}m ${s}d` : `${m} mnt`;
	}

	$effect(() => {
		if (adminStore.selectedBranchId) {
			void fetchSummary();
		}
	});
</script>

<div class="space-y-6">
	<div class="flex flex-wrap items-end justify-between gap-4 rounded-2xl border border-slate-800 bg-slate-900 p-5">
		<div>
			<h2 class="text-xl font-bold text-white">Analitik SLA & Kinerja Layanan</h2>
			<p class="text-xs text-slate-400">Ringkasan antrean harian, jam sibuk, dan performa loket.</p>
		</div>

		<div class="flex flex-wrap items-end gap-3">
			<div>
				<label for="from-date" class="mb-1 block text-[11px] font-semibold text-slate-400 uppercase">Dari</label>
				<input
					id="from-date"
					type="date"
					bind:value={fromDate}
					class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
				/>
			</div>
			<div>
				<label for="to-date" class="mb-1 block text-[11px] font-semibold text-slate-400 uppercase">Sampai</label>
				<input
					id="to-date"
					type="date"
					bind:value={toDate}
					class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
				/>
			</div>
			<button
				type="button"
				disabled={loading}
				onclick={fetchSummary}
				class="rounded-xl bg-emerald-500 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
			>
				Terapkan
			</button>
			<button
				type="button"
				disabled={exporting || !adminStore.selectedBranchId}
				onclick={exportCSV}
				class="rounded-xl border border-slate-700 bg-slate-950 px-4 py-2 text-sm font-semibold text-slate-200 hover:border-emerald-500 disabled:opacity-50"
			>
				{exporting ? 'Mengunduh...' : 'Export CSV'}
			</button>
		</div>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
			{errorMsg}
		</div>
	{/if}

	{#if loading && !summary}
		<div class="h-48 animate-pulse rounded-2xl bg-slate-900"></div>
	{:else if summary}
		<!-- 4 KPI Cards -->
		<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
			<div class="rounded-2xl border border-slate-800 bg-slate-900 p-5">
				<div class="text-xs font-semibold text-slate-400 uppercase">Total Tiket</div>
				<div class="mt-2 font-mono text-3xl font-black text-white">{summary.total_tickets}</div>
				<div class="mt-1 text-xs text-slate-400">
					Selesai: {summary.completed_tickets} &bull; Menunggu: {summary.waiting_tickets}
				</div>
			</div>

			<div class="rounded-2xl border border-slate-800 bg-slate-900 p-5">
				<div class="text-xs font-semibold text-slate-400 uppercase">Rata-rata Tunggu</div>
				<div class="mt-2 font-mono text-3xl font-black text-sky-400">
					{formatDuration(summary.avg_wait_seconds)}
				</div>
				<div class="mt-1 text-xs text-slate-400">Waktu cetak hingga dipanggil</div>
			</div>

			<div class="rounded-2xl border border-slate-800 bg-slate-900 p-5">
				<div class="text-xs font-semibold text-slate-400 uppercase">Rata-rata Layanan</div>
				<div class="mt-2 font-mono text-3xl font-black text-emerald-400">
					{formatDuration(summary.avg_service_seconds)}
				</div>
				<div class="mt-1 text-xs text-slate-400">Durasi pelayanan di loket</div>
			</div>

			<div class="rounded-2xl border border-slate-800 bg-slate-900 p-5">
				<div class="text-xs font-semibold text-slate-400 uppercase">No-Show Rate</div>
				<div class="mt-2 font-mono text-3xl font-black text-amber-400">
					{summary.no_show_rate_percent.toFixed(1)}%
				</div>
				<div class="mt-1 text-xs text-slate-400">Skipped: {summary.skipped_tickets}</div>
			</div>
		</div>

		<!-- Peak Hours SVG Bar Chart -->
		<section class="rounded-2xl border border-slate-800 bg-slate-900 p-6">
			<div class="mb-4 flex items-center justify-between">
				<h3 class="text-sm font-bold tracking-wider text-slate-300 uppercase">Distribusi Kedatangan Per Jam (00–23)</h3>
				<span class="text-xs text-slate-400">Puncak: {maxHourCount} tiket/jam</span>
			</div>
			<div class="w-full overflow-x-auto">
				<svg viewBox="0 0 720 200" class="h-52 w-full min-w-[600px]">
					{#each summary.hourly_distribution as bucket, idx (bucket.hour)}
						{@const barHeight = Math.round((bucket.count / maxHourCount) * 145)}
						{@const x = idx * 30 + 6}
						{@const y = 165 - barHeight}
						<g>
							<rect
								{x}
								y={y}
								width="20"
								height={Math.max(2, barHeight)}
								rx="4"
								class={bucket.count > 0 ? 'fill-emerald-500' : 'fill-slate-800'}
							/>
							{#if bucket.count > 0}
								<text
									x={x + 10}
									y={y - 5}
									text-anchor="middle"
									class="fill-slate-300 text-[10px] font-mono"
								>
									{bucket.count}
								</text>
							{/if}
							<text
								x={x + 10}
								y="185"
								text-anchor="middle"
								class="fill-slate-500 text-[10px] font-mono"
							>
								{String(bucket.hour).padStart(2, '0')}
							</text>
						</g>
					{/each}
				</svg>
			</div>
		</section>

		<!-- Counter Performance & Service Breakdown -->
		<div class="grid gap-6 lg:grid-cols-2">
			<section class="rounded-2xl border border-slate-800 bg-slate-900 p-6">
				<h3 class="mb-4 text-sm font-bold tracking-wider text-slate-300 uppercase">Performa Per Loket</h3>
				<div class="overflow-x-auto">
					<table class="w-full text-left text-sm">
						<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
							<tr>
								<th class="py-2">Loket</th>
								<th class="py-2 text-right">Dilayani</th>
								<th class="py-2 text-right">Avg Durasi</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-slate-800/70">
							{#each summary.counter_performance as cp (cp.counter_id)}
								<tr>
									<td class="py-2.5 font-medium text-white">
										{cp.counter_name} <span class="font-mono text-xs text-slate-400">({cp.counter_code})</span>
									</td>
									<td class="py-2.5 text-right font-mono text-emerald-400">{cp.tickets_served}</td>
									<td class="py-2.5 text-right font-mono text-slate-300">{formatDuration(cp.avg_service_seconds)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>

			<section class="rounded-2xl border border-slate-800 bg-slate-900 p-6">
				<h3 class="mb-4 text-sm font-bold tracking-wider text-slate-300 uppercase">Breakdown Per Layanan</h3>
				<div class="overflow-x-auto">
					<table class="w-full text-left text-sm">
						<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
							<tr>
								<th class="py-2">Layanan</th>
								<th class="py-2 text-right">Total</th>
								<th class="py-2 text-right">Selesai</th>
								<th class="py-2 text-right">Avg Tunggu</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-slate-800/70">
							{#each summary.service_breakdown as sb (sb.service_id)}
								<tr>
									<td class="py-2.5 font-medium text-white">{sb.service_name}</td>
									<td class="py-2.5 text-right font-mono text-slate-200">{sb.total_tickets}</td>
									<td class="py-2.5 text-right font-mono text-emerald-400">{sb.completed_tickets}</td>
									<td class="py-2.5 text-right font-mono text-sky-300">{formatDuration(sb.avg_wait_seconds)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>
		</div>
	{/if}
</div>
