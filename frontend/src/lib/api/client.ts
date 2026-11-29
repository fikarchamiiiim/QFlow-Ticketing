import { env } from '$env/dynamic/public';
import type { APIEnvelope, APIErrorPayload, User } from '$lib/types';

export class APIClientError extends Error {
	code: string;
	status: number;
	details?: Record<string, unknown>;

	constructor(status: number, code: string, message: string, details?: Record<string, unknown>) {
		super(message);
		this.status = status;
		this.code = code;
		this.details = details;
	}
}

export interface RequestOptions {
	method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE';
	body?: unknown;
	deviceToken?: string;
	idempotencyKey?: string;
	skipAuthRefresh?: boolean;
}

export function getAPIBaseURL(): string {
	return env.PUBLIC_API_BASE_URL || 'http://localhost:8080/api/v1';
}

export function getWSBaseURL(): string {
	return env.PUBLIC_WS_BASE_URL || 'ws://localhost:8080';
}

const ACCESS_TOKEN_STORAGE_KEY = 'qflow_access_token';
const USER_STORAGE_KEY = 'qflow_user';

let inMemoryAccessToken: string | null = null;
let refreshPromise: Promise<string | null> | null = null;

export function getAccessToken(): string | null {
	if (inMemoryAccessToken) return inMemoryAccessToken;
	if (typeof window !== 'undefined') {
		inMemoryAccessToken = sessionStorage.getItem(ACCESS_TOKEN_STORAGE_KEY);
	}
	return inMemoryAccessToken;
}

export function setSessionAuth(token: string | null, user: User | null): void {
	inMemoryAccessToken = token;
	if (typeof window === 'undefined') return;
	if (token) {
		sessionStorage.setItem(ACCESS_TOKEN_STORAGE_KEY, token);
	} else {
		sessionStorage.removeItem(ACCESS_TOKEN_STORAGE_KEY);
	}
	if (user) {
		sessionStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user));
	} else {
		sessionStorage.removeItem(USER_STORAGE_KEY);
	}
}

export function getStoredUser(): User | null {
	if (typeof window === 'undefined') return null;
	const raw = sessionStorage.getItem(USER_STORAGE_KEY);
	if (!raw) return null;
	try {
		return JSON.parse(raw) as User;
	} catch {
		return null;
	}
}

async function tryRefreshToken(): Promise<string | null> {
	if (refreshPromise) return refreshPromise;
	refreshPromise = (async () => {
		try {
			const res = await fetch(`${getAPIBaseURL()}/auth/refresh`, {
				method: 'POST',
				credentials: 'include'
			});
			if (!res.ok) {
				setSessionAuth(null, null);
				return null;
			}
			const json = (await res.json()) as APIEnvelope<{ access_token: string; user: User }>;
			setSessionAuth(json.data.access_token, json.data.user);
			return json.data.access_token;
		} catch {
			return null;
		} finally {
			refreshPromise = null;
		}
	})();
	return refreshPromise;
}

export async function apiFetch<T>(path: string, opts: RequestOptions = {}): Promise<T> {
	const headers: Record<string, string> = {};
	if (opts.body !== undefined) {
		headers['Content-Type'] = 'application/json';
	}
	if (opts.deviceToken) {
		headers['X-Device-Token'] = opts.deviceToken;
	} else {
		const token = getAccessToken();
		if (token) {
			headers['Authorization'] = `Bearer ${token}`;
		}
	}
	if (opts.idempotencyKey) {
		headers['Idempotency-Key'] = opts.idempotencyKey;
	}

	const doRequest = () =>
		fetch(`${getAPIBaseURL()}${path}`, {
			method: opts.method ?? 'GET',
			headers,
			credentials: 'include',
			body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined
		});

	let res = await doRequest();

	// Automatic single-flight refresh on HTTP 401 for user sessions
	if (res.status === 401 && !opts.deviceToken && !opts.skipAuthRefresh) {
		const newToken = await tryRefreshToken();
		if (newToken) {
			headers['Authorization'] = `Bearer ${newToken}`;
			res = await doRequest();
		}
	}

	if (!res.ok) {
		let errCode = 'HTTP_ERROR';
		let errMsg = `Request failed (${res.status})`;
		let details: Record<string, unknown> | undefined;
		try {
			const errBody = (await res.json()) as APIErrorPayload;
			if (errBody?.error) {
				errCode = errBody.error.code;
				errMsg = errBody.error.message;
				details = errBody.error.details;
			}
		} catch {
			// non-JSON response
		}
		throw new APIClientError(res.status, errCode, errMsg, details);
	}

	const json = (await res.json()) as APIEnvelope<T>;
	return json.data;
}
