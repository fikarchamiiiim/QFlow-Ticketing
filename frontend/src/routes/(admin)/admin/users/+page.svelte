<script lang="ts">
	import { APIClientError, apiFetch } from '$lib/api/client';
	import { adminStore } from '$lib/stores/admin.svelte';
	import { authStore } from '$lib/stores/auth.svelte';
	import type { Role, User } from '$lib/types';

	let users = $state<User[]>([]);
	let username = $state('');
	let fullName = $state('');
	let password = $state('');
	let role = $state<Role>('counter_staff');
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);

	async function loadUsers() {
		const branchId = adminStore.selectedBranchId;
		if (!branchId) return;
		users = await apiFetch<User[]>(`/users?branch_id=${encodeURIComponent(branchId)}`);
	}

	async function createUser(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errorMsg = null;
		try {
			await apiFetch<User>('/users', {
				method: 'POST',
				body: {
					branch_id: role === 'super_admin' ? null : adminStore.selectedBranchId,
					username,
					full_name: fullName,
					password,
					role
				}
			});
			username = '';
			fullName = '';
			password = '';
			await loadUsers();
		} catch (err) {
			errorMsg = err instanceof APIClientError ? err.message : 'Gagal membuat akun pengguna.';
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		if (adminStore.selectedBranchId) {
			void loadUsers();
		}
	});
</script>

<div class="space-y-6">
	<div>
		<h2 class="text-xl font-bold text-white">Manajemen Pengguna & Petugas</h2>
		<p class="text-xs text-slate-400">Kelola akun petugas loket dan admin cabang.</p>
	</div>

	{#if errorMsg}
		<div class="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">{errorMsg}</div>
	{/if}

	<form onsubmit={createUser} class="grid gap-3 rounded-2xl border border-slate-800 bg-slate-900 p-5 sm:grid-cols-5">
		<input
			type="text"
			required
			bind:value={username}
			placeholder="Username"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		/>
		<input
			type="text"
			required
			bind:value={fullName}
			placeholder="Nama Lengkap"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		/>
		<input
			type="password"
			required
			minlength="6"
			bind:value={password}
			placeholder="Password (min 6)"
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		/>
		<select
			bind:value={role}
			class="rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:border-emerald-500 focus:outline-none"
		>
			<option value="counter_staff">counter_staff</option>
			<option value="branch_admin">branch_admin</option>
			{#if authStore.user?.role === 'super_admin'}
				<option value="super_admin">super_admin</option>
			{/if}
		</select>
		<button
			type="submit"
			disabled={busy}
			class="rounded-xl bg-emerald-500 px-4 py-2 text-sm font-bold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
		>
			+ Tambah User
		</button>
	</form>

	<div class="overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900">
		<table class="w-full text-left text-sm">
			<thead class="border-b border-slate-800 text-xs text-slate-400 uppercase">
				<tr>
					<th class="px-5 py-3">Username</th>
					<th class="px-5 py-3">Nama Lengkap</th>
					<th class="px-5 py-3">Role</th>
					<th class="px-5 py-3">Status</th>
				</tr>
			</thead>
			<tbody class="divide-y divide-slate-800">
				{#each users as u (u.id)}
					<tr>
						<td class="px-5 py-3.5 font-mono font-bold text-white">{u.username}</td>
						<td class="px-5 py-3.5 text-slate-200">{u.full_name}</td>
						<td class="px-5 py-3.5 font-mono text-xs text-emerald-300">{u.role}</td>
						<td class="px-5 py-3.5">
							<span class={`rounded-full px-2.5 py-0.5 text-xs font-bold ${u.is_active ? 'bg-emerald-500/20 text-emerald-300' : 'bg-rose-500/20 text-rose-300'}`}>
								{u.is_active ? 'ACTIVE' : 'INACTIVE'}
							</span>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
