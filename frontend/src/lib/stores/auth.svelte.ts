import { apiFetch, getAccessToken, getStoredUser, setSessionAuth } from '$lib/api/client';
import type { User } from '$lib/types';

class AuthStore {
	user = $state<User | null>(null);
	initialized = $state(false);
	loading = $state(false);

	isAuthenticated = $derived(this.user !== null && getAccessToken() !== null);

	async init(): Promise<void> {
		if (this.initialized) return;
		const cachedUser = getStoredUser();
		const token = getAccessToken();
		if (cachedUser && token) {
			this.user = cachedUser;
			try {
				const me = await apiFetch<User>('/auth/me');
				this.user = me;
			} catch {
				this.user = null;
				setSessionAuth(null, null);
			}
		}
		this.initialized = true;
	}

	async login(username: string, password: string): Promise<User> {
		this.loading = true;
		try {
			const res = await apiFetch<{ access_token: string; user: User }>('/auth/login', {
				method: 'POST',
				body: { username, password },
				skipAuthRefresh: true
			});
			setSessionAuth(res.access_token, res.user);
			this.user = res.user;
			this.initialized = true;
			return res.user;
		} finally {
			this.loading = false;
		}
	}

	async logout(): Promise<void> {
		try {
			await apiFetch('/auth/logout', { method: 'POST', skipAuthRefresh: true });
		} catch {
			// best effort
		}
		setSessionAuth(null, null);
		this.user = null;
	}
}

export const authStore = new AuthStore();
