<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { APIClientError, apiFetch } from '$lib/api/client';
	import ActiveTicketPanel from '$lib/components/staff/ActiveTicketPanel.svelte';
	import HoldList from '$lib/components/staff/HoldList.svelte';
	import TransferModal from '$lib/components/staff/TransferModal.svelte';
	import WaitingQueueList from '$lib/components/staff/WaitingQueueList.svelte';
	import { authStore } from '$lib/stores/auth.svelte';
	import { WSClient } from '$lib/ws/socket.svelte';
	import type {
		Branch,
		Counter,
		CounterStatus,
		DisplaySnapshot,
		EventEnvelope,
		Service,
		Ticket,
		TicketPriority
	} from '$lib/types';

	const wsClient = new WSClient();

	let branches = $state<Branch[]>([]);
	let selectedBranchId = $state<string>('');
	let services = $state<Service[]>([]);
	let counters = $state<Counter[]>([]);
	let selectedCounterId = $state<string>('');
	let snapshot = $state<DisplaySnapshot | null>(null);

	let loading = $state(true);
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);
	let transferOpen = $state(false);

	const selectedBranch = $derived(branches.find((b) => b.id === selectedBranchId) ?? null);
	const visibleCounters = $derived.by(() => {
		if (authStore.user?.role === 'counter_staff') {
			return counters.filter((c) => !c.assigned_user_id || c.assigned_user_id === authStore.user?.id);
		}
		return counters;
	});
	const selectedCounterSnap = $derived(
		snapshot?.counters.find((c) => c.counter.id === selectedCounterId) ?? null
	);
	const activeCounter = $derived(
		selectedCounterSnap?.counter ?? visibleCounters.find((c) => c.id === selectedCounterId) ?? null
	);
	const activeTicket = $derived(selectedCounterSnap?.current_ticket ?? null);

	const counterWaitingTickets = $derived.by(() => {
		const all = snapshot?.waiting_tickets ?? [];
		if (!activeCounter || activeCounter.service_ids.length === 0) return all;
		const allowed = new Set(activeCounter.service_ids);
		return all.filter((t) => allowed.has(t.service_id));
	});

	async function loadInitialData() {
		loading = true;
		errorMsg = null;
		try {
			await authStore.init();
			if (!authStore.isAuthenticated || !authStore.user) {
				await goto('/login');
				return;
			}
			branches = await apiFetch<Branch[]>('/branches');
			if (branches.length === 0) {
				loading = false;
				return;
			}
			selectedBranchId = authStore.user.branch_id ?? branches[0].id;
			await loadBranchWorkspace(selectedBranchId);
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal memuat workstation petugas.';
		} finally {
			loading = false;
		}
	}

	async function loadBranchWorkspace(branchId: string) {
		const [svcs, cnts] = await Promise.all([
			apiFetch<Service[]>(`/branches/${branchId}/services`),
			apiFetch<Counter[]>(`/branches/${branchId}/counters`)
		]);
		services = svcs;
		counters = cnts;

		const branch = branches.find((b) => b.id === branchId);
		if (branch) {
			snapshot = await apiFetch<DisplaySnapshot>(`/display/${encodeURIComponent(branch.code)}/snapshot`);
		}

		// Prefer counter assigned to current user; for counter_staff only allow assigned or unassigned counters
		const allowed =
			authStore.user?.role === 'counter_staff'
				? cnts.filter((c) => !c.assigned_user_id || c.assigned_user_id === authStore.user?.id)
				: cnts;
		const assigned = allowed.find((c) => c.assigned_user_id === authStore.user?.id);
		const targetCounter = assigned ?? allowed[0] ?? null;
		selectedCounterId = targetCounter?.id ?? '';

		connectWS();
	}

	function connectWS() {
		if (!selectedBranchId || !selectedCounterId) return;
		wsClient.connect(
			{
				scope: 'counter',
				branch_id: selectedBranchId,
				counter_id: selectedCounterId
			},
			handleWSEvent
		);
	}

	function handleWSEvent(env: EventEnvelope) {
		if (env.type === 'SNAPSHOT_SYNC') {
			snapshot = env.payload as unknown as DisplaySnapshot;
			return;
		}
		if (selectedBranch) {
			void apiFetch<DisplaySnapshot>(`/display/${encodeURIComponent(selectedBranch.code)}/snapshot`)
				.then((s) => {
					snapshot = s;
				})
				.catch(() => {});
		}
	}

	async function runAction(fn: () => Promise<void>) {
		busy = true;
		errorMsg = null;
		try {
			await fn();
			if (selectedBranch) {
				snapshot = await apiFetch<DisplaySnapshot>(
					`/display/${encodeURIComponent(selectedBranch.code)}/snapshot`
				);
			}
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Aksi gagal diproses.';
		} finally {
			busy = false;
		}
	}

	function handleToggleStatus(status: CounterStatus) {
		if (!activeCounter) return;
		void runAction(async () => {
			await apiFetch(`/counters/${activeCounter.id}`, {
				method: 'PATCH',
				body: { status }
			});
		});
	}

	function handleCallNext() {
		if (!activeCounter) return;
		void runAction(async () => {
			await apiFetch(`/counters/${activeCounter.id}/call-next`, {
				method: 'POST',
				idempotencyKey: `call-${activeCounter.id}-${Date.now()}`
			});
		});
	}

	function handleRecall() {
		if (!activeTicket) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${activeTicket.id}/recall`, { method: 'POST' });
		});
	}

	function handleServe() {
		if (!activeTicket) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${activeTicket.id}/serve`, { method: 'POST' });
		});
	}

	function handleHold(reason: string) {
		if (!activeTicket) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${activeTicket.id}/hold`, {
				method: 'POST',
				body: { reason }
			});
		});
	}

	function handleSkip(ticketId: string) {
		void runAction(async () => {
			await apiFetch(`/tickets/${ticketId}/skip`, { method: 'POST' });
		});
	}

	function handleResume(ticketId: string) {
		if (!activeCounter) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${ticketId}/resume`, {
				method: 'POST',
				body: { counter_id: activeCounter.id }
			});
		});
	}

	function handleRequeue(ticketId: string) {
		void runAction(async () => {
			await apiFetch(`/tickets/${ticketId}/requeue`, { method: 'POST' });
		});
	}

	function handleComplete() {
		if (!activeTicket) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${activeTicket.id}/complete`, { method: 'POST' });
		});
	}

	function handleTransfer(targetServiceId: string, priority: TicketPriority) {
		if (!activeTicket) return;
		void runAction(async () => {
			await apiFetch(`/tickets/${activeTicket.id}/transfer`, {
				method: 'POST',
				idempotencyKey: `xfer-${activeTicket.id}-${Date.now()}`,
				body: { target_service_id: targetServiceId, priority }
			});
			transferOpen = false;
		});
	}

	function onCounterChange(e: Event) {
		selectedCounterId = (e.currentTarget as HTMLSelectElement).value;
		connectWS();
	}

	function onKeyDown(e: KeyboardEvent) {
		const target = e.target as HTMLElement | null;
		if (target && (target.tagName === 'INPUT' || target.tagName === 'SELECT' || target.tagName === 'TEXTAREA')) {
			return;
		}
		if (transferOpen || busy) return;

		const key = e.key.toLowerCase();
		if (key === 'n' && !activeTicket && activeCounter?.status === 'OPEN') {
			e.preventDefault();
			handleCallNext();
		} else if (key === 'r' && activeTicket?.status === 'CALLED') {
			e.preventDefault();
			handleRecall();
		} else if (key === 's' && activeTicket?.status === 'CALLED') {
			e.preventDefault();
			handleServe();
		} else if (key === 'c' && activeTicket?.status === 'SERVING') {
			e.preventDefault();
			handleComplete();
		} else if (key === 't' && activeTicket?.status === 'SERVING') {
			e.preventDefault();
			transferOpen = true;
		}
	}

	async function handleLogout() {
		wsClient.disconnect();
		await authStore.logout();
		await goto('/login');
	}

	onMount(() => {
		void loadInitialData();
	});

	onDestroy(() => {
		wsClient.disconnect();
	});
</script>

<svelte:window onkeydown={onKeyDown} />

<main class="mx-auto min-h-screen max-w-7xl px-6 py-6">
	<header class="mb-6 flex flex-wrap items-center justify-between gap-4 border-b border-slate-800 pb-5">
		<div>
			<div class="flex items-center gap-3">
				<a href="/" class="rounded-lg bg-emerald-500 px-2.5 py-1 font-mono text-xs font-black text-slate-950">QFLOW</a>
				<h1 class="text-2xl font-extrabold text-white">Workstation Petugas Loket</h1>
			</div>
			<p class="mt-1 text-xs text-slate-400">
				{selectedBranch?.name ?? '-'} &bull; Petugas: <strong class="text-slate-200">{authStore.user?.full_name ?? '-'}</strong>
			</p>
		</div>

		<div class="flex flex-wrap items-center gap-3">
			{#if visibleCounters.length > 0}
				<select
					value={selectedCounterId}
					onchange={onCounterChange}
					class="rounded-xl border border-slate-700 bg-slate-900 px-3.5 py-2 text-sm font-semibold text-white focus:border-emerald-500 focus:outline-none"
				>
					{#each visibleCounters as c (c.id)}
						<option value={c.id}>{c.name} ({c.code})</option>
					{/each}
				</select>
			{/if}

			<div class="flex items-center gap-2 rounded-full border border-slate-800 bg-slate-900 px-3 py-1.5 text-xs font-semibold">
				<span
					class={`h-2 w-2 rounded-full ${
						wsClient.status === 'CONNECTED'
							? 'bg-emerald-400'
							: wsClient.status === 'RECONNECTING'
								? 'bg-amber-400 animate-pulse'
								: 'bg-rose-500'
					}`}
				></span>
				<span>{wsClient.status}</span>
			</div>

			<button
				type="button"
				onclick={handleLogout}
				class="rounded-xl border border-slate-700 px-3.5 py-2 text-xs font-bold text-slate-300 hover:bg-slate-800"
			>
				Logout
			</button>
		</div>
	</header>

	{#if errorMsg}
		<div class="mb-5 rounded-2xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
			{errorMsg}
		</div>
	{/if}

	{#if loading}
		<div class="h-64 animate-pulse rounded-3xl bg-slate-900"></div>
	{:else if visibleCounters.length === 0}
		<div class="rounded-3xl border border-amber-500/40 bg-amber-500/10 p-6 text-sm text-amber-200">
			Belum ada loket yang di-assign ke akun Anda atau berstatus unassigned. Silakan hubungi admin cabang.
		</div>
	{:else}
		<div class="grid gap-6 lg:grid-cols-12">
			<div class="space-y-6 lg:col-span-7">
				<ActiveTicketPanel
					counter={activeCounter}
					ticket={activeTicket}
					{busy}
					onToggleStatus={handleToggleStatus}
					onCallNext={handleCallNext}
					onRecall={handleRecall}
					onServe={handleServe}
					onHold={handleHold}
					onSkip={() => activeTicket && handleSkip(activeTicket.id)}
					onComplete={handleComplete}
					onOpenTransfer={() => (transferOpen = true)}
				/>

				<WaitingQueueList tickets={counterWaitingTickets} {services} />
			</div>

			<div class="lg:col-span-5">
				<HoldList
					heldTickets={snapshot?.held_tickets ?? []}
					skippedTickets={snapshot?.skipped_tickets ?? []}
					{busy}
					canResume={activeCounter?.status === 'OPEN' && !activeTicket}
					onResume={handleResume}
					onSkipHeld={handleSkip}
					onRequeue={handleRequeue}
				/>
			</div>
		</div>
	{/if}

	<TransferModal
		open={transferOpen}
		currentServiceId={activeTicket?.service_id ?? ''}
		defaultPriority={activeTicket?.priority ?? 'REGULAR'}
		{services}
		{busy}
		onClose={() => (transferOpen = false)}
		onConfirm={handleTransfer}
	/>
</main>
