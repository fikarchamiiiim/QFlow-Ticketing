<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { env as publicEnv } from '$env/dynamic/public';
	import { page } from '$app/state';
	import { announcer } from '$lib/audio/announcer';
	import { WSClient } from '$lib/ws/socket.svelte';
	import type {
		CounterSnapshot,
		DisplaySnapshot,
		EventEnvelope,
		RecentCallItem,
		ServiceWaitingSummary,
		Ticket
	} from '$lib/types';

	const branchCode = $derived(page.params.branchCode ?? 'RS-PUSAT');
	const deviceToken = $derived(
		page.url.searchParams.get('token') ??
			(branchCode.toUpperCase() === 'RS-SELATAN'
				? 'display-selatan-01:dev-secret-123'
				: 'display-pusat-01:dev-secret-123')
	);

	const wsClient = new WSClient();
	const displaySoundEnabled = !['false', '0', 'off', 'no'].includes(
		(publicEnv.PUBLIC_DISPLAY_SOUND_ENABLED ?? 'true').trim().toLowerCase()
	);

	let snapshot = $state<DisplaySnapshot | null>(null);
	let audioUnlocked = $state(!displaySoundEnabled);
	let highlightedTicketID = $state<string | null>(null);
	let clockStr = $state('');

	let clockTimer: ReturnType<typeof setInterval> | null = null;
	let flashTimer: ReturnType<typeof setTimeout> | null = null;

	const spotlight = $derived<RecentCallItem | null>(snapshot?.recent_calls?.[0] ?? null);

	function triggerHighlight(ticketId: string) {
		highlightedTicketID = ticketId;
		if (flashTimer) clearTimeout(flashTimer);
		flashTimer = setTimeout(() => {
			highlightedTicketID = null;
		}, 4500);
	}

	function handleWSEvent(env: EventEnvelope) {
		if (env.type === 'SNAPSHOT_SYNC') {
			snapshot = env.payload as unknown as DisplaySnapshot;
			return;
		}
		if (!snapshot) return;

		const p = env.payload as Record<string, unknown>;

		if (env.type === 'TICKET_CREATED') {
			const svcId = String(p.service_id ?? '');
			const waitCount = Number(p.waiting_count ?? 0);
			snapshot.waiting_counts_by_service = snapshot.waiting_counts_by_service.map((s: ServiceWaitingSummary) =>
				s.service_id === svcId ? { ...s, waiting_count: waitCount } : s
			);
			return;
		}

		if (env.type === 'TICKET_CALLED' || env.type === 'TICKET_RECALLED') {
			const ticket = p.ticket as Ticket | undefined;
			const counterObj = p.counter as { id: string; code: string; name: string } | undefined;
			const serviceObj = p.service as { id: string; code: string; name: string } | undefined;
			if (!ticket || !counterObj) return;

			// Update counter card
			snapshot.counters = snapshot.counters.map((cs: CounterSnapshot) =>
				cs.counter.id === counterObj.id
					? {
							...cs,
							current_ticket: ticket,
							service_code: serviceObj?.code ?? cs.service_code,
							service_name: serviceObj?.name ?? cs.service_name
						}
					: cs
			);

			// Decrement waiting count on first call
			if (env.type === 'TICKET_CALLED' && serviceObj) {
				snapshot.waiting_counts_by_service = snapshot.waiting_counts_by_service.map((s) =>
					s.service_id === serviceObj.id
						? { ...s, waiting_count: Math.max(0, s.waiting_count - 1) }
						: s
				);
			}

			// Prepend to recent_calls (max 5)
			const callItem: RecentCallItem = {
				ticket_id: ticket.id,
				ticket_number: ticket.ticket_number,
				priority: ticket.priority,
				status: ticket.status,
				counter_id: counterObj.id,
				counter_code: counterObj.code,
				counter_name: counterObj.name,
				service_name: serviceObj?.name ?? '',
				called_at: ticket.last_called_at ?? env.timestamp
			};
			snapshot.recent_calls = [
				callItem,
				...snapshot.recent_calls.filter((r) => r.ticket_id !== ticket.id)
			].slice(0, 5);

			triggerHighlight(ticket.id);
			if (displaySoundEnabled && p.play_tts) {
				announcer.enqueue({
					ticketNumber: ticket.ticket_number,
					counterName: counterObj.name,
					serviceName: serviceObj?.name
				});
			}
			return;
		}

		if (env.type === 'TICKET_SERVING') {
			const ticket = p.ticket as Ticket | undefined;
			const counterId = String(p.counter_id ?? ticket?.counter_id ?? '');
			if (!ticket) return;
			snapshot.counters = snapshot.counters.map((cs) =>
				cs.counter.id === counterId ? { ...cs, current_ticket: ticket } : cs
			);
			return;
		}

		if (
			env.type === 'TICKET_HELD' ||
			env.type === 'TICKET_SKIPPED' ||
			env.type === 'TICKET_COMPLETED' ||
			env.type === 'TICKET_TRANSFERRED' ||
			env.type === 'TICKET_CANCELLED'
		) {
			const ticket = (p.ticket ?? p.old_ticket) as Ticket | undefined;
			const counterId = String(p.counter_id ?? ticket?.counter_id ?? '');
			if (counterId) {
				snapshot.counters = snapshot.counters.map((cs) =>
					cs.counter.id === counterId ? { ...cs, current_ticket: undefined } : cs
				);
			}
			if (ticket) {
				snapshot.recent_calls = snapshot.recent_calls.filter((r) => r.ticket_id !== ticket.id);
			}
			return;
		}

		if (env.type === 'COUNTER_STATUS_CHANGED') {
			const counterId = String(p.counter_id ?? '');
			const nextStatus = String(p.status ?? '') as CounterSnapshot['counter']['status'];
			snapshot.counters = snapshot.counters.map((cs) =>
				cs.counter.id === counterId ? { ...cs, counter: { ...cs.counter, status: nextStatus } } : cs
			);
		}
	}

	async function unlockDisplayAudio() {
		await announcer.unlock();
		audioUnlocked = true;
		if (!document.fullscreenElement) {
			void document.documentElement.requestFullscreen().catch(() => {});
		}
	}

	onMount(() => {
		const updateClock = () => {
			clockStr = new Date().toLocaleTimeString('id-ID', {
				hour: '2-digit',
				minute: '2-digit',
				second: '2-digit'
			});
		};
		updateClock();
		clockTimer = setInterval(updateClock, 1000);

		wsClient.connect(
			{
				scope: 'display',
				branch_code: branchCode
			},
			handleWSEvent,
			deviceToken
		);
	});

	onDestroy(() => {
		if (clockTimer) clearInterval(clockTimer);
		if (flashTimer) clearTimeout(flashTimer);
		wsClient.disconnect();
	});
</script>

<main class="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-white">
	{#if !audioUnlocked}
		<div class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/95 p-6">
			<div class="max-w-lg rounded-3xl border border-slate-700 bg-slate-900 p-8 text-center shadow-2xl">
				<h1 class="text-3xl font-extrabold text-white">TV Display Ruang Tunggu</h1>
				<p class="mt-3 text-slate-300">
					Klik tombol di bawah ini satu kali untuk mengaktifkan suara panggilan antrean (TTS Bahasa Indonesia) dan mode layar penuh.
				</p>
				<button
					type="button"
					onclick={unlockDisplayAudio}
					class="mt-6 w-full rounded-2xl bg-emerald-500 px-6 py-4 text-lg font-extrabold text-slate-950 transition hover:bg-emerald-400"
				>
					Aktifkan Layar & Suara
				</button>
			</div>
		</div>
	{/if}

	<!-- Top Header -->
	<header class="flex items-center justify-between border-b border-slate-800 bg-slate-900/90 px-8 py-4">
		<div class="flex items-center gap-4">
			<span class="rounded-xl bg-emerald-500 px-3 py-1.5 font-mono text-lg font-black text-slate-950">QFLOW</span>
			<div>
				<h1 class="text-2xl font-extrabold tracking-tight">{snapshot?.branch.name ?? branchCode}</h1>
				<p class="text-xs text-slate-400">{snapshot?.branch.address ?? 'Informasi Antrean Real-Time'}</p>
			</div>
		</div>

		<div class="flex items-center gap-6">
			<div class="flex items-center gap-2 rounded-full border border-slate-700 bg-slate-950 px-3.5 py-1.5 text-xs font-semibold">
				<span
					class={`h-2.5 w-2.5 rounded-full ${
						wsClient.status === 'CONNECTED'
							? 'bg-emerald-400'
							: wsClient.status === 'RECONNECTING'
								? 'bg-amber-400 animate-pulse'
								: 'bg-rose-500'
					}`}
				></span>
				<span>{wsClient.status}</span>
			</div>
			<div class="font-mono text-3xl font-bold text-emerald-300">{clockStr}</div>
		</div>
	</header>

	<!-- Main 16:9 Grid -->
	<div class="grid flex-1 grid-cols-12 gap-6 overflow-hidden p-6">
		<!-- Left: Spotlight + Active Counters -->
		<section class="col-span-8 flex flex-col gap-6 overflow-hidden">
			<!-- Spotlight -->
			<div
				class={`flex flex-1 flex-col justify-between rounded-3xl border-2 p-8 ${
					spotlight && highlightedTicketID === spotlight.ticket_id
						? 'animate-call-flash border-emerald-400 bg-emerald-950/50'
						: 'border-slate-800 bg-gradient-to-br from-slate-900 to-slate-900/60'
				}`}
			>
				<div class="flex items-center justify-between">
					<span class="text-sm font-bold tracking-widest text-emerald-400 uppercase">Panggilan Terbaru</span>
					{#if spotlight}
						<span class="rounded-full bg-emerald-500/20 px-4 py-1 text-sm font-bold text-emerald-300">
							{spotlight.service_name}
						</span>
					{/if}
				</div>

				{#if spotlight}
					<div class="my-auto flex items-center justify-between gap-8">
						<div>
							<div class="text-sm text-slate-400">Nomor Antrean</div>
							<div class="font-mono text-8xl font-black tracking-tight text-white">
								{spotlight.ticket_number}
							</div>
						</div>
						<div class="text-right">
							<div class="text-sm text-slate-400">Menuju ke</div>
							<div class="text-5xl font-extrabold text-amber-300">{spotlight.counter_name}</div>
							<div class="mt-2 font-mono text-sm text-slate-400">{spotlight.priority}</div>
						</div>
					</div>
				{:else}
					<div class="my-auto text-center text-3xl font-bold text-slate-500">
						Belum ada panggilan aktif
					</div>
				{/if}
			</div>

			<!-- Active Counters Grid -->
			<div class="grid grid-cols-3 gap-4">
				{#each snapshot?.counters ?? [] as cs (cs.counter.id)}
					<div
						class={`rounded-2xl border p-5 ${
							cs.current_ticket && highlightedTicketID === cs.current_ticket.id
								? 'animate-call-flash border-emerald-400 bg-emerald-950/40'
								: 'border-slate-800 bg-slate-900'
						}`}
					>
						<div class="flex items-center justify-between">
							<span class="text-sm font-bold text-slate-300">{cs.counter.name}</span>
							<span
								class={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${
									cs.counter.status === 'OPEN'
										? 'bg-emerald-500/20 text-emerald-300'
										: cs.counter.status === 'PAUSED'
											? 'bg-amber-500/20 text-amber-300'
											: 'bg-slate-700 text-slate-400'
								}`}
							>
								{cs.counter.status}
							</span>
						</div>
						<div class="mt-3 font-mono text-4xl font-black text-white">
							{cs.current_ticket ? cs.current_ticket.ticket_number : '---'}
						</div>
						<div class="mt-1 text-xs text-slate-400">
							{cs.current_ticket ? `${cs.service_name ?? ''} (${cs.current_ticket.status})` : 'Menunggu panggilan'}
						</div>
					</div>
				{/each}
			</div>
		</section>

		<!-- Right Sidebar: Waiting Queues & Recent Calls -->
		<aside class="col-span-4 flex flex-col gap-5 overflow-hidden">
			<div class="rounded-3xl border border-slate-800 bg-slate-900 p-6">
				<h2 class="mb-4 text-sm font-bold tracking-wider text-slate-400 uppercase">Antrean Menunggu</h2>
				<div class="space-y-3">
					{#each snapshot?.waiting_counts_by_service ?? [] as svc (svc.service_id)}
						<div class="flex items-center justify-between rounded-2xl bg-slate-950 px-4 py-3">
							<div>
								<div class="font-bold text-white">{svc.service_name}</div>
								<div class="text-xs text-slate-400">Estimasi ~{svc.eta_minutes} menit</div>
							</div>
							<div class="font-mono text-2xl font-black text-emerald-400">{svc.waiting_count}</div>
						</div>
					{/each}
				</div>
			</div>

			<div class="flex-1 overflow-hidden rounded-3xl border border-slate-800 bg-slate-900 p-6">
				<h2 class="mb-4 text-sm font-bold tracking-wider text-slate-400 uppercase">Riwayat Panggilan</h2>
				<div class="space-y-2.5">
					{#each snapshot?.recent_calls ?? [] as rc (rc.ticket_id)}
						<div class="flex items-center justify-between rounded-xl border border-slate-800 bg-slate-950/70 px-4 py-2.5">
							<span class="font-mono text-xl font-extrabold text-white">{rc.ticket_number}</span>
							<span class="text-sm font-semibold text-amber-300">{rc.counter_name}</span>
						</div>
					{/each}
				</div>
			</div>
		</aside>
	</div>

	<!-- Running Footer -->
	<footer class="border-t border-slate-800 bg-slate-900 px-8 py-2.5 text-sm text-slate-300">
		Silakan pindai QR Code pada struk tiket Anda untuk memantau sisa antrean dan perpindahan poli langsung dari ponsel.
	</footer>
</main>
