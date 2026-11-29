<script lang="ts">
	import { goto } from '$app/navigation';

	let trackingToken = $state('');
	let branchCode = $state('RS-PUSAT');

	function openTracker(e: SubmitEvent) {
		e.preventDefault();
		if (trackingToken.trim()) {
			void goto(`/track/${encodeURIComponent(trackingToken.trim())}`);
		}
	}
</script>

<main class="mx-auto flex min-h-screen max-w-6xl flex-col justify-center px-6 py-12">
	<div class="mb-10 flex flex-col gap-3">
		<span class="inline-flex w-fit items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-semibold tracking-wider text-emerald-300 uppercase">
			QFlow Real-Time Queue & Smart Ticketing
		</span>
		<h1 class="text-4xl font-bold tracking-tight text-white sm:text-5xl">
			Portal Operasional Antrean Multi-Cabang
		</h1>
		<p class="max-w-2xl text-slate-400">
			Pilih antarmuka operasional untuk cabang <strong class="text-slate-200">{branchCode}</strong> atau lacak perjalanan tiket pengunjung secara real-time.
		</p>
		<div class="mt-2 flex items-center gap-3">
			<label for="branch-input" class="text-sm text-slate-400">Kode Cabang:</label>
			<input
				id="branch-input"
				bind:value={branchCode}
				class="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm font-mono uppercase text-white focus:border-emerald-500 focus:outline-none"
			/>
		</div>
	</div>

	<div class="grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
		<a
			href={`/kiosk/${branchCode}`}
			class="group rounded-2xl border border-slate-800 bg-slate-900/70 p-6 transition hover:border-emerald-500/60 hover:bg-slate-900"
		>
			<div class="mb-3 text-xs font-semibold tracking-wider text-emerald-400 uppercase">Pengunjung</div>
			<h2 class="text-xl font-bold text-white group-hover:text-emerald-300">Kiosk Touch UI</h2>
			<p class="mt-2 text-sm text-slate-400">Layar sentuh cetak nomor antrean & struk QR Code mandiri.</p>
		</a>

		<a
			href={`/display/${branchCode}`}
			class="group rounded-2xl border border-slate-800 bg-slate-900/70 p-6 transition hover:border-sky-500/60 hover:bg-slate-900"
		>
			<div class="mb-3 text-xs font-semibold tracking-wider text-sky-400 uppercase">Ruang Tunggu</div>
			<h2 class="text-xl font-bold text-white group-hover:text-sky-300">TV Lobby Display</h2>
			<p class="mt-2 text-sm text-slate-400">Papan informasi 16:9 real-time dengan chime & suara TTS id-ID.</p>
		</a>

		<a
			href="/staff/counter"
			class="group rounded-2xl border border-slate-800 bg-slate-900/70 p-6 transition hover:border-amber-500/60 hover:bg-slate-900"
		>
			<div class="mb-3 text-xs font-semibold tracking-wider text-amber-400 uppercase">Petugas</div>
			<h2 class="text-xl font-bold text-white group-hover:text-amber-300">Staff Workstation</h2>
			<p class="mt-2 text-sm text-slate-400">Call Next, Recall, Serve, Hold, Skip, Requeue & Transfer poli.</p>
		</a>

		<a
			href="/admin"
			class="group rounded-2xl border border-slate-800 bg-slate-900/70 p-6 transition hover:border-violet-500/60 hover:bg-slate-900"
		>
			<div class="mb-3 text-xs font-semibold tracking-wider text-violet-400 uppercase">Manajemen</div>
			<h2 class="text-xl font-bold text-white group-hover:text-violet-300">Admin & Analytics</h2>
			<p class="mt-2 text-sm text-slate-400">Kelola cabang, layanan, loket, perangkat IoT live, SLA & CSV.</p>
		</a>
	</div>

	<form
		onsubmit={openTracker}
		class="mt-8 flex flex-col gap-3 rounded-2xl border border-slate-800 bg-slate-900/50 p-6 sm:flex-row sm:items-center"
	>
		<div class="flex-1">
			<h3 class="text-sm font-semibold text-white">Buka Mobile QR Tracker</h3>
			<p class="text-xs text-slate-400">Masukkan tracking token tiket untuk melihat status perjalanan antrean.</p>
		</div>
		<input
			type="text"
			bind:value={trackingToken}
			placeholder="Contoh: MSRzkaHgsZrVQPynyOIEAA"
			class="rounded-xl border border-slate-700 bg-slate-950 px-4 py-2.5 text-sm text-white placeholder-slate-500 focus:border-emerald-500 focus:outline-none sm:w-72"
		/>
		<button
			type="submit"
			class="rounded-xl bg-emerald-500 px-5 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400"
		>
			Lacak Tiket
		</button>
	</form>
</main>
