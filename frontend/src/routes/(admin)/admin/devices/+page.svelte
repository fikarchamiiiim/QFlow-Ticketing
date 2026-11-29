<script lang="ts">
	import { onDestroy } from 'svelte';
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import { WSClient } from '$lib/ws/socket.svelte';
	import type { DeviceType, EventEnvelope, IoTDevice, RegisterDeviceResult } from '$lib/types';

	const wsClient = new WSClient();

	let devices = $state<IoTDevice[]>([]);
	let deviceUID = $state('');
	let deviceType = $state<DeviceType>('COUNTER_DISPLAY');
	let revealedSecret = $state<{ uid: string; secret: string } | null>(null);
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);

	async function loadDevices(branchId: string) {
		devices = await apiFetch<IoTDevice[]>(`/branches/${branchId}/devices`);
	}

	function connectStaffWS(branchId: string) {
		wsClient.connect({ scope: 'staff', branch_id: branchId }, (env: EventEnvelope) => {
			if (env.type !== 'IOT_DEVICE_STATUS') return;
			const p = env.payload as {
				device_uid?: string;
				status?: 'ONLINE' | 'OFFLINE';
				telemetry?: Record<string, unknown>;
			};
			if (!p.device_uid || !p.status) return;
			devices = devices.map((d) =>
				d.device_uid === p.device_uid
					? {
							...d,
							status: p.status!,
							telemetry: p.telemetry ?? d.telemetry,
							last_seen_at: env.timestamp
						}
					: d
			);
		});
	}

	async function registerDevice(e: SubmitEvent) {
		e.preventDefault();
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		busy = true;
		errorMsg = null;
		try {
			const res = await apiFetch<RegisterDeviceResult>(`/branches/${branchId}/devices`, {
				method: 'POST',
				body: { device_uid: deviceUID, device_type: deviceType }
			});
			revealedSecret = { uid: res.device.device_uid, secret: res.auth_secret };
			deviceUID = '';
			await loadDevices(branchId);
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal mendaftarkan perangkat.';
		} finally {
			busy = false;
		}
	}

	async function rotateSecret(deviceId: string) {
		busy = true;
		errorMsg = null;
		try {
			const res = await apiFetch<RegisterDeviceResult>(`/devices/${deviceId}/rotate-secret`, {
				method: 'POST'
			});
			revealedSecret = { uid: res.device.device_uid, secret: res.auth_secret };
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal merotasi secret perangkat.';
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		const branchId = adminStore.selectedBranchId;
		if (branchId) {
			void loadDevices(branchId);
			connectStaffWS(branchId);
		}
	});

	onDestroy(() => {
		wsClient.disconnect();
	});
</script>

<div class="space-y-6">
	<div class="flex flex-wrap items-center justify-between gap-4">
		<div>
			<h2 class="text-xl font-bold text-white">Monitor Perangkat IoT & Kiosk</h2>
			<p class="text-xs text-slate-400">
				Pemantauan status ONLINE/OFFLINE secara real-time melalui MQTT LWT + Heartbeat + WebSocket.
			</p>
		</div>
		<div class="flex items-center gap-2 rounded-full border border-slate-800 bg-slate-900 px-3.5 py-1.5 text-xs font-semibold">
			<span class={`h-2 w-2 rounded-full ${wsClient.status === 'CONNECTED' ? 'bg-emerald-400' : 'bg-amber-400 animate-pulse'}`}></span>
			<span>WS: {wsClient.status}</span>
		</div>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{errorMsg}</div>
	{/if}

	{#if revealedSecret}
		<div class="rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 text-sm text-amber-100">
			<div class="font-bold">Secret Perangkat ({revealedSecret.uid}) — Simpan sekarang:</div>
			<div class="mt-1 font-mono text-xs break-all text-white">
				{revealedSecret.uid}:{revealedSecret.secret}
			</div>
		</div>
	{/if}

	<form onsubmit={registerDevice} class="grid gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-5 sm:grid-cols-3">
		<input
			type="text"
			required
			bind:value={deviceUID}
			placeholder="Device UID (mis. esp32-c4-01)"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		/>
		<select
			bind:value={deviceType}
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		>
			<option value="COUNTER_DISPLAY">COUNTER_DISPLAY</option>
			<option value="COUNTER_BUTTON">COUNTER_BUTTON</option>
			<option value="KIOSK_PRINTER">KIOSK_PRINTER</option>
			<option value="KIOSK_BUTTON">KIOSK_BUTTON</option>
			<option value="KIOSK_DEVICE">KIOSK_DEVICE</option>
			<option value="DISPLAY_DEVICE">DISPLAY_DEVICE</option>
		</select>
		<button
			type="submit"
			disabled={busy}
			class="rounded-xl bg-emerald-500 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
		>
			+ Registrasi Perangkat
		</button>
	</form>

	<div class="overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900">
		<table class="w-full text-left text-sm">
			<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
				<tr>
					<th class="px-5 py-3">Device UID</th>
					<th class="px-5 py-3">Tipe</th>
					<th class="px-5 py-3">Status</th>
					<th class="px-5 py-3">Firmware & Telemetri</th>
					<th class="px-5 py-3 text-right">Aksi</th>
				</tr>
			</thead>
			<tbody class="divide-y divide-slate-800">
				{#each devices as dev (dev.id)}
					<tr>
						<td class="px-5 py-3.5 font-mono font-bold text-white">{dev.device_uid}</td>
						<td class="px-5 py-3.5 font-mono text-xs text-slate-300">{dev.device_type}</td>
						<td class="px-5 py-3.5">
							<span
								class={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-bold ${
									dev.status === 'ONLINE'
										? 'bg-emerald-500/20 text-emerald-300'
										: 'bg-rose-500/20 text-rose-300'
								}`}
							>
								<span class={`h-1.5 w-1.5 rounded-full ${dev.status === 'ONLINE' ? 'bg-emerald-400' : 'bg-rose-400'}`}></span>
								{dev.status}
							</span>
						</td>
						<td class="px-5 py-3.5 font-mono text-xs text-slate-400">
							{#if dev.firmware_version}fw={dev.firmware_version}{/if}
							{#if dev.telemetry && dev.telemetry.rssi !== undefined}
								&bull; rssi={dev.telemetry.rssi}dBm
							{/if}
						</td>
						<td class="px-5 py-3.5 text-right">
							<button
								type="button"
								disabled={busy}
								onclick={() => rotateSecret(dev.id)}
								class="rounded-lg border border-slate-700 px-3 py-1 text-xs font-semibold text-slate-200 hover:border-amber-400"
							>
								Rotate Secret
							</button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
