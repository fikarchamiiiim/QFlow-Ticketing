<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { page } from '$app/state';
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { WSClient } from '$lib/ws/socket.svelte';
	import type { EventEnvelope, JourneyTrackResult } from '$lib/types';

	const token = $derived(page.params.token ?? '');
	const wsClient = new WSClient();

	let track = $state<JourneyTrackResult | null>(null);
	let loading = $state(true);
	let errorMsg = $state<string | null>(null);

	async function refreshTrack() {
		if (!token) return;
		try {
			track = await apiFetch<JourneyTrackResult>(`/public/track/${encodeURIComponent(token)}`);
			errorMsg = null;
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Tiket tidak ditemukan.';
		} finally {
			loading = false;
		}
	}

	function handleEvent(env: EventEnvelope) {
		if (env.type === 'SNAPSHOT_SYNC') {
			const p = env.payload as { journey_detail?: JourneyTrackResult };
			if (p.journey_detail) {
				track = p.journey_detail;
				loading = false;
				return;
			}
		}
		if (env.type === 'TICKET_CALLED' || env.type === 'TICKET_RECALLED') {
			if (typeof navigator !== 'undefined' && 'vibrate' in navigator) {
				navigator.vibrate([200, 100, 200]);
			}
		}
		// Refresh authoritative journey timeline & live queue position
		void refreshTrack();
	}

	onMount(() => {
		void refreshTrack();
		wsClient.connect({ scope: 'journey', tracking_token: token }, handleEvent);
	});

	onDestroy(() => {
		wsClient.disconnect();
	});

	function badgeColor(status: string): string {
		switch (status) {
			case 'CALLED':
				return 'bg-emerald-500 text-slate-950';
			case 'SERVING':
				return 'bg-sky-500 text-slate-950';
			case 'HOLD':
				return 'bg-amber-500 text-slate-950';
			case 'WAITING':
				return 'bg-slate-700 text-white';
			case 'COMPLETED':
			case 'TRANSFERRED':
				return 'bg-emerald-500/20 text-emerald-300';
			default:
				return 'bg-rose-500/20 text-rose-300';
		}
	}
</script>

<main class="mx-auto min-h-screen max-w-md px-4 py-6">
	<header class="mb-5 flex items-center justify-between">
		<div>
			<div class="text-xs font-bold tracking-wider text-emerald-400 uppercase">QFlow Live Tracker</div>
			<h1 class="text-lg font-bold text-white">{track?.branch.name ?? 'Pelacakan Antrean'}</h1>
		</div>
		<div class="flex items-center gap-1.5 rounded-full border border-slate-800 bg-slate-900 px-3 py-1 text-[11px] font-semibold">
			<span
				class={`h-2 w-2 rounded-full ${
					wsClient.status === 'CONNECTED'
						? 'bg-emerald-400'
						: wsClient.status === 'RECONNECTING'
							? 'bg-amber-400 animate-pulse'
							: 'bg-rose-500'
				}`}
			></span>
			<span>{wsClient.status === 'CONNECTED' ? 'LIVE' : wsClient.status}</span>
		</div>
	</header>

	{#if loading}
		<div class="h-48 animate-pulse rounded-3xl bg-slate-900"></div>
	{:else if errorMsg}
		<div class="rounded-2xl border border-rose-500/40 bg-rose-500/10 p-5 text-sm text-rose-200">
			{errorMsg}
		</div>
	{:else if track}
		{#if track.active_stage}
			{#if track.active_stage.ticket.status === 'CALLED'}
				<div class="animate-call-flash mb-5 rounded-3xl border-2 border-emerald-400 bg-emerald-500/20 p-5 text-center">
					<div class="text-xs font-bold tracking-widest text-emerald-300 uppercase">Giliran Anda Dipanggil!</div>
					<div class="mt-1 text-2xl font-black text-white">
						Silakan menuju {track.active_stage.counter_name ?? 'Loket'}
					</div>
				</div>
			{/if}

			<section class="mb-6 rounded-3xl border border-slate-800 bg-slate-900 p-6 text-center">
				<div class="text-xs font-semibold tracking-wider text-slate-400 uppercase">
					{track.active_stage.service_name}
				</div>
				<div class="mt-2 font-mono text-6xl font-black text-white">
					{track.active_stage.ticket.ticket_number}
				</div>
				<div class="mt-3">
					<span class={`inline-block rounded-full px-3.5 py-1 text-xs font-bold ${badgeColor(track.active_stage.ticket.status)}`}>
						{track.active_stage.ticket.status}
					</span>
				</div>

				{#if track.active_stage.ticket.status === 'WAITING'}
					<div class="mt-5 grid grid-cols-2 gap-3 border-t border-slate-800 pt-4 text-sm">
						<div class="rounded-2xl bg-slate-950 p-3">
							<div class="text-xs text-slate-400">Posisi Antrean</div>
							<div class="mt-0.5 text-xl font-extrabold text-white">#{track.queue_position}</div>
						</div>
						<div class="rounded-2xl bg-slate-950 p-3">
							<div class="text-xs text-slate-400">Estimasi Tunggu</div>
							<div class="mt-0.5 text-xl font-extrabold text-emerald-400">~{track.eta_minutes} mnt</div>
						</div>
					</div>
				{:else if track.active_stage.counter_name}
					<div class="mt-4 rounded-2xl bg-slate-950 p-3 text-sm text-slate-300">
						Dilayani di <strong class="text-white">{track.active_stage.counter_name}</strong>
					</div>
				{/if}
			</section>
		{:else}
			<section class="mb-6 rounded-3xl border border-emerald-500/30 bg-emerald-500/10 p-6 text-center">
				<div class="text-lg font-bold text-emerald-300">Kunjungan Selesai</div>
				<p class="mt-1 text-xs text-slate-300">Status perjalanan: {track.journey.status}</p>
			</section>
		{/if}

		<!-- Journey Timeline -->
		<section class="rounded-3xl border border-slate-800 bg-slate-900 p-5">
			<h2 class="mb-4 text-xs font-bold tracking-wider text-slate-400 uppercase">Riwayat Perjalanan Layanan</h2>
			<ol class="space-y-4">
				{#each track.stages as st, idx (st.ticket.id)}
					<li class="flex items-start gap-3">
						<div class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-slate-800 font-mono text-xs font-bold text-emerald-400">
							{idx + 1}
						</div>
						<div class="flex-1 border-b border-slate-800/80 pb-3 last:border-none">
							<div class="flex items-center justify-between gap-2">
								<span class="font-bold text-white">{st.service_name}</span>
								<span class={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${badgeColor(st.ticket.status)}`}>
									{st.ticket.status}
								</span>
							</div>
							<div class="mt-1 flex items-center justify-between text-xs text-slate-400">
								<span class="font-mono">{st.ticket.ticket_number}</span>
								{#if st.counter_name}
									<span>{st.counter_name}</span>
								{/if}
							</div>
						</div>
					</li>
				{/each}
			</ol>
		</section>
	{/if}
</main>
