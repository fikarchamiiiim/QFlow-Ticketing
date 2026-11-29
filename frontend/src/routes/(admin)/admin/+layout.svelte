<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { adminStore } from '$lib/stores/admin.svelte';
	import { authStore } from '$lib/stores/auth.svelte';

	let { children } = $props();
	let ready = $state(false);

	const navItems = [
		{ href: '/admin/analytics', label: 'Analytics SLA' },
		{ href: '/admin/branches', label: 'Branches' },
		{ href: '/admin/services', label: 'Services' },
		{ href: '/admin/counters', label: 'Counters' },
		{ href: '/admin/users', label: 'Users' },
		{ href: '/admin/devices', label: 'IoT Devices' }
	];

	onMount(async () => {
		await authStore.init();
		if (!authStore.isAuthenticated || !authStore.user) {
			await goto('/login');
			return;
		}
		if (authStore.user.role !== 'super_admin' && authStore.user.role !== 'branch_admin') {
			await goto('/staff/counter');
			return;
		}
		await adminStore.loadBranches();
		ready = true;
	});

	async function handleLogout() {
		await authStore.logout();
		await goto('/login');
	}
</script>

{#if !ready}
	<div class="flex min-h-screen items-center justify-center text-slate-400">
		Memuat Admin Portal...
	</div>
{:else}
	<div class="flex min-h-screen flex-col bg-slate-950 lg:flex-row">
		<aside class="w-full border-b border-slate-800 bg-slate-900/90 p-5 lg:w-64 lg:shrink-0 lg:border-r lg:border-b-0">
			<div class="flex items-center justify-between">
				<a href="/" class="flex items-center gap-2">
					<span class="rounded-lg bg-emerald-500 px-2.5 py-1 font-mono text-xs font-black text-slate-950">QFLOW</span>
					<span class="font-bold text-white">Admin Portal</span>
				</a>
			</div>

			<div class="mt-5">
				<label for="admin-branch-select" class="mb-1.5 block text-[11px] font-bold tracking-wider text-slate-400 uppercase">
					Cabang Aktif
				</label>
				<select
					id="admin-branch-select"
					bind:value={adminStore.selectedBranchId}
					disabled={authStore.user?.role !== 'super_admin'}
					class="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm font-semibold text-white focus:border-emerald-500 focus:outline-none disabled:opacity-75"
				>
					{#each adminStore.branches as b (b.id)}
						<option value={b.id}>{b.name} ({b.code})</option>
					{/each}
				</select>
			</div>

			<nav class="mt-6 flex flex-wrap gap-1.5 lg:flex-col">
				{#each navItems as item (item.href)}
					{@const active =
						page.url.pathname === item.href ||
						(page.url.pathname === '/admin' && item.href === '/admin/analytics')}
					<a
						href={item.href}
						class={`rounded-xl px-3.5 py-2.5 text-sm font-semibold transition ${
							active
								? 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
								: 'text-slate-300 hover:bg-slate-800 hover:text-white'
						}`}
					>
						{item.label}
					</a>
				{/each}
			</nav>

			<div class="mt-8 border-t border-slate-800 pt-4 text-xs text-slate-400">
				<div class="font-semibold text-slate-200">{authStore.user?.full_name}</div>
				<div class="font-mono text-[11px] text-emerald-400">{authStore.user?.role}</div>
				<button
					type="button"
					onclick={handleLogout}
					class="mt-3 w-full rounded-xl border border-slate-700 px-3 py-2 text-xs font-bold text-slate-300 hover:bg-slate-800"
				>
					Logout
				</button>
			</div>
		</aside>

		<div class="flex-1 p-6 lg:p-8">
			{@render children()}
		</div>
	</div>
{/if}
