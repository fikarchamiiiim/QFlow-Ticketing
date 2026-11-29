import { apiFetch } from '$lib/api/client';
import { authStore } from '$lib/stores/auth.svelte';
import type { Branch } from '$lib/types';

class AdminContextStore {
	branches = $state<Branch[]>([]);
	selectedBranchId = $state<string>('');
	loading = $state(false);

	selectedBranch = $derived(
		this.branches.find((b) => b.id === this.selectedBranchId) ?? null
	);

	async loadBranches(): Promise<void> {
		this.loading = true;
		try {
			this.branches = await apiFetch<Branch[]>('/branches');
			if (this.branches.length > 0 && !this.branches.some((b) => b.id === this.selectedBranchId)) {
				this.selectedBranchId = authStore.user?.branch_id ?? this.branches[0].id;
			}
		} finally {
			this.loading = false;
		}
	}
}

export const adminStore = new AdminContextStore();
