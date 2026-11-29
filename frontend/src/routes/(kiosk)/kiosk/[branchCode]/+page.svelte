<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { page } from '$app/state';
	import QRCode from 'qrcode';
	import { APIClientError, apiFetch } from '$lib/api/client';
	import type { IssuedTicketResult, KioskMenuResult, KioskServiceMenuItem, TicketPriority } from '$lib/types';

	const branchCode = $derived(page.params.branchCode ?? 'RS-PUSAT');
	const deviceToken = $derived(
		page.url.searchParams.get('token') ??
			(branchCode.toUpperCase() === 'RS-SELATAN'
				? 'kiosk-selatan-01:dev-secret-123'
				: 'kiosk-pusat-01:dev-secret-123')
	);

	let menu = $state<KioskMenuResult | null>(null);
	let priority = $state<TicketPriority>('REGULAR');
	let loading = $state(true);
	let issuing = $state(false);
	let errorMsg = $state<string | null>(null);
	let issued = $state<IssuedTicketResult | null>(null);
	let qrSvg = $state<string>('');
	let countdown = $state(8);

	let refreshTimer: ReturnType<typeof setInterval> | null = null;
	let modalTimer: ReturnType<typeof setInterval> | null = null;

	async function loadMenu() {
		try {
			menu = await apiFetch<KioskMenuResult>(`/kiosk/${encodeURIComponent(branchCode)}/menu`);
			errorMsg = null;
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal memuat menu layanan.';
		} finally {
			loading = false;
		}
	}

	async function takeTicket(svc: KioskServiceMenuItem) {
		if (!svc.is_open_now || issuing) return;
		issuing = true;
		errorMsg = null;
		try {
			const idemKey = `kiosk-${branchCode}-${svc.id}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
			const res = await apiFetch<IssuedTicketResult>(
				`/kiosk/${encodeURIComponent(branchCode)}/tickets`,
				{
					method: 'POST',
					deviceToken,
					idempotencyKey: idemKey,
					body: {
						service_id: svc.id,
						priority
					}
				}
			);
			const trackURL = `${window.location.origin}${res.journey.track_url}`;
			qrSvg = await QRCode.toString(trackURL, { type: 'svg', margin: 1, width: 200 });
			issued = res;
			priority = 'REGULAR';
			startResetCountdown();
			void loadMenu();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal mencetak tiket.';
		} finally {
			issuing = false;
		}
	}

	function startResetCountdown() {
		stopResetCountdown();
		countdown = 8;
		modalTimer = setInterval(() => {
			countdown--;
			if (countdown <= 0) {
				closeModal();
			}
		}, 1000);
	}

	function stopResetCountdown() {
		if (modalTimer) {
			clearInterval(modalTimer);
			modalTimer = null;
		}
	}

	function closeModal() {
		stopResetCountdown();
		issued = null;
		qrSvg = '';
	}

	function toggleFullscreen() {
		if (!document.fullscreenElement) {
			void document.documentElement.requestFullscreen().catch(() => {});
		} else {
			void document.exitFullscreen().catch(() => {});
		}
	}

	onMount(() => {
		void loadMenu();
		refreshTimer = setInterval(() => void loadMenu(), 15000);
	});

	onDestroy(() => {
		if (refreshTimer) clearInterval(refreshTimer);
		stopResetCountdown();
	});
</script>

<main class="min-h-screen bg-slate-950 px-6 py-8">
	<div class="mx-auto max-w-5xl">
		<header class="no-print mb-8 flex flex-wrap items-center justify-between gap-4 border-b border-slate-800 pb-6">
			<div>
				<p class="text-xs font-semibold tracking-widest text-emerald-400 uppercase">Kiosk Mandiri</p>
				<h1 class="mt-1 text-3xl font-extrabold text-white">
					{menu?.branch.name ?? branchCode}
				</h1>
				<p class="text-sm text-slate-400">Sentuh layanan yang Anda butuhkan untuk mencetak nomor antrean.</p>
			</div>
			<button
				type="button"
				onclick={toggleFullscreen}
				class="rounded-xl border border-slate-700 bg-slate-900 px-4 py-2.5 text-sm font-medium text-slate-200 hover:border-slate-500"
			>
				Layar Penuh
			</button>
		</header>

		{#if errorMsg}
			<div class="no-print mb-6 rounded-2xl border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-200">
				{errorMsg}
			</div>
		{/if}

		<!-- Priority Selector -->
		<section class="no-print mb-8">
			<h2 class="mb-3 text-sm font-semibold tracking-wider text-slate-400 uppercase">Kategori Pengunjung</h2>
			<div class="grid grid-cols-3 gap-3">
				<button
					type="button"
					onclick={() => (priority = 'REGULAR')}
					class={`rounded-2xl border-2 px-4 py-4 text-left transition ${
						priority === 'REGULAR'
							? 'border-emerald-400 bg-emerald-500/15 text-white'
							: 'border-slate-800 bg-slate-900 text-slate-300 hover:border-slate-700'
					}`}
				>
					<div class="text-lg font-bold">Reguler</div>
					<div class="text-xs text-slate-400">Pengunjung umum</div>
				</button>

				<button
					type="button"
					onclick={() => (priority = 'PRIORITY')}
					class={`rounded-2xl border-2 px-4 py-4 text-left transition ${
						priority === 'PRIORITY'
							? 'border-amber-400 bg-amber-500/15 text-white'
							: 'border-slate-800 bg-slate-900 text-slate-300 hover:border-slate-700'
					}`}
				>
					<div class="text-lg font-bold">Prioritas</div>
					<div class="text-xs text-slate-400">Lansia, ibu hamil, disabilitas</div>
				</button>

				<button
					type="button"
					onclick={() => (priority = 'EMERGENCY')}
					class={`rounded-2xl border-2 px-4 py-4 text-left transition ${
						priority === 'EMERGENCY'
							? 'border-rose-400 bg-rose-500/15 text-white'
							: 'border-slate-800 bg-slate-900 text-slate-300 hover:border-slate-700'
					}`}
				>
					<div class="text-lg font-bold">Gawat Darurat</div>
					<div class="text-xs text-slate-400">Penanganan segera</div>
				</button>
			</div>
		</section>

		<!-- Services Grid -->
		{#if loading}
			<div class="grid gap-5 sm:grid-cols-2">
				{#each [1, 2, 3, 4] as item (item)}
					<div class="h-44 animate-pulse rounded-3xl bg-slate-900"></div>
				{/each}
			</div>
		{:else if menu}
			<div class="no-print grid gap-5 sm:grid-cols-2">
				{#each menu.services as svc (svc.id)}
					<button
						type="button"
						disabled={!svc.is_open_now || issuing}
						onclick={() => takeTicket(svc)}
						class={`flex flex-col justify-between rounded-3xl border-2 p-7 text-left transition active:scale-[0.99] ${
							svc.is_open_now
								? 'border-slate-800 bg-slate-900 hover:border-emerald-500 hover:bg-slate-800/80'
								: 'cursor-not-allowed border-slate-800/60 bg-slate-900/40 opacity-55'
						}`}
					>
						<div class="flex items-start justify-between gap-4">
							<div>
								<span class="inline-block rounded-lg bg-emerald-500/15 px-3 py-1 font-mono text-sm font-bold text-emerald-300">
									Kode {svc.prefix}
								</span>
								<h3 class="mt-3 text-2xl font-extrabold text-white">{svc.name}</h3>
							</div>
							{#if !svc.is_open_now}
								<span class="rounded-full bg-rose-500/20 px-3 py-1 text-xs font-semibold text-rose-300">
									Tutup
								</span>
							{/if}
						</div>

						<div class="mt-6 flex items-center justify-between border-t border-slate-800 pt-4 text-sm">
							{#if svc.is_open_now}
								<span class="text-slate-300">
									Menunggu: <strong class="text-white">{svc.waiting_count}</strong>
								</span>
								<span class="font-medium text-emerald-400">
									Estimasi ~{svc.eta_minutes} menit
								</span>
							{:else}
								<span class="text-rose-300">
									Jam layanan: {svc.open_time.slice(0, 5)} – {svc.close_time.slice(0, 5)}
								</span>
							{/if}
						</div>
					</button>
				{/each}
			</div>
		{/if}
	</div>

	<!-- Receipt Modal (Auto-reset 8 seconds) -->
	{#if issued}
		<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/85 p-4 backdrop-blur-sm">
			<div class="w-full max-w-md rounded-3xl border border-slate-700 bg-white p-8 text-center text-slate-900 shadow-2xl">
				<div class="text-xs font-bold tracking-widest text-slate-500 uppercase">
					{menu?.branch.name}
				</div>
				<div class="mt-1 text-lg font-bold text-slate-800">{issued.service.name}</div>

				<div class="my-5 rounded-2xl bg-slate-100 py-5">
					<div class="text-xs font-semibold tracking-wider text-slate-500 uppercase">Nomor Antrean</div>
					<div class="mt-1 font-mono text-6xl font-black tracking-tight text-slate-950">
						{issued.ticket.ticket_number}
					</div>
					<div class="mt-2 inline-block rounded-full bg-slate-900 px-3 py-0.5 text-xs font-semibold text-white">
						{issued.ticket.priority}
					</div>
				</div>

				<div class="grid grid-cols-2 gap-3 text-sm text-slate-700">
					<div class="rounded-xl bg-slate-50 p-2.5">
						<div class="text-xs text-slate-500">Posisi</div>
						<div class="font-bold">#{issued.queue_position}</div>
					</div>
					<div class="rounded-xl bg-slate-50 p-2.5">
						<div class="text-xs text-slate-500">Estimasi Tunggu</div>
						<div class="font-bold">~{issued.eta_minutes} menit</div>
					</div>
				</div>

				<div class="my-5 flex flex-col items-center">
					{#if qrSvg}
						<div class="rounded-2xl border border-slate-200 p-2">
							{@html qrSvg}
						</div>
					{/if}
					<p class="mt-2 text-xs text-slate-500">
						Pindai QR untuk melacak antrean secara real-time di HP Anda
					</p>
					<a
						href={issued.journey.track_url}
						target="_blank"
						class="no-print mt-1 font-mono text-xs text-emerald-700 underline"
					>
						{issued.journey.track_url}
					</a>
				</div>

				<div class="no-print mt-4 flex gap-3">
					<button
						type="button"
						onclick={() => window.print()}
						class="flex-1 rounded-xl border border-slate-300 px-4 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-100"
					>
						Cetak Struk
					</button>
					<button
						type="button"
						onclick={closeModal}
						class="flex-1 rounded-xl bg-slate-900 px-4 py-3 text-sm font-semibold text-white hover:bg-slate-800"
					>
						Selesai ({countdown}s)
					</button>
				</div>
			</div>
		</div>
	{/if}
</main>
