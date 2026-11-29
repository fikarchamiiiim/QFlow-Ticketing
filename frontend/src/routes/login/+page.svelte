<script lang="ts">
	import { goto } from '$app/navigation';
	import { APIClientError } from '$lib/api/client';
	import { authStore } from '$lib/stores/auth.svelte';

	let username = $state('staff_pusat_1');
	let password = $state('Password123!');
	let errorMsg = $state<string | null>(null);
	let submitting = $state(false);

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		errorMsg = null;
		submitting = true;
		try {
			const user = await authStore.login(username, password);
			if (user.role === 'super_admin' || user.role === 'branch_admin') {
				await goto('/admin');
			} else {
				await goto('/staff/counter');
			}
		} catch (err) {
			if (err instanceof APIClientError) {
				errorMsg = err.message;
			} else {
				errorMsg = 'Gagal terhubung ke server QFlow.';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<main class="flex min-h-screen items-center justify-center px-4 py-12">
	<div class="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900/90 p-8 shadow-2xl">
		<div class="mb-6">
			<a href="/" class="text-xs font-medium text-emerald-400 hover:underline">&larr; Kembali ke Beranda</a>
			<h1 class="mt-3 text-2xl font-bold text-white">Login Petugas QFlow</h1>
			<p class="mt-1 text-sm text-slate-400">Masuk untuk mengelola loket dan memanggil antrean.</p>
		</div>

		{#if errorMsg}
			<div class="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
				{errorMsg}
			</div>
		{/if}

		<form onsubmit={handleSubmit} class="space-y-4">
			<div>
				<label for="username" class="mb-1.5 block text-sm font-medium text-slate-300">Username</label>
				<input
					id="username"
					type="text"
					required
					bind:value={username}
					class="w-full rounded-xl border border-slate-700 bg-slate-950 px-4 py-2.5 text-white focus:border-emerald-500 focus:outline-none"
				/>
			</div>

			<div>
				<label for="password" class="mb-1.5 block text-sm font-medium text-slate-300">Password</label>
				<input
					id="password"
					type="password"
					required
					bind:value={password}
					class="w-full rounded-xl border border-slate-700 bg-slate-950 px-4 py-2.5 text-white focus:border-emerald-500 focus:outline-none"
				/>
			</div>

			<button
				type="submit"
				disabled={submitting}
				class="w-full rounded-xl bg-emerald-500 px-4 py-3 text-sm font-bold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-50"
			>
				{submitting ? 'Memproses...' : 'Masuk'}
			</button>
		</form>

		<div class="mt-6 rounded-xl border border-slate-800 bg-slate-950/70 p-3 text-xs text-slate-400">
			<div class="font-semibold text-slate-300">Akun Demo:</div>
			<div class="mt-1 font-mono">staff_pusat_1 / Password123!</div>
			<div class="font-mono">admin_pusat / Password123!</div>
		</div>
	</div>
</main>
