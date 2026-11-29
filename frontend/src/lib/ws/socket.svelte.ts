import { apiFetch, getWSBaseURL } from '$lib/api/client';
import type { EventEnvelope } from '$lib/types';

export type WSConnectionState = 'DISCONNECTED' | 'CONNECTING' | 'CONNECTED' | 'RECONNECTING';

export interface WSTicketRequest {
	scope: 'display' | 'staff' | 'counter' | 'journey';
	branch_id?: string;
	branch_code?: string;
	counter_id?: string;
	tracking_token?: string;
}

export class WSClient {
	status = $state<WSConnectionState>('DISCONNECTED');
	lastError = $state<string | null>(null);

	private socket: WebSocket | null = null;
	private closedByUser = false;
	private reconnectAttempt = 0;
	private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
	private ticketReq: WSTicketRequest | null = null;
	private deviceToken: string | undefined;
	private onEvent: ((env: EventEnvelope) => void) | null = null;

	connect(
		ticketReq: WSTicketRequest,
		onEvent: (env: EventEnvelope) => void,
		deviceToken?: string
	): void {
		this.disconnect();
		this.closedByUser = false;
		this.ticketReq = ticketReq;
		this.onEvent = onEvent;
		this.deviceToken = deviceToken;
		this.reconnectAttempt = 0;
		void this.openConnection();
	}

	disconnect(): void {
		this.closedByUser = true;
		if (this.reconnectTimer) {
			clearTimeout(this.reconnectTimer);
			this.reconnectTimer = null;
		}
		if (this.socket) {
			this.socket.onclose = null;
			this.socket.close(1000, 'client disconnect');
			this.socket = null;
		}
		this.status = 'DISCONNECTED';
	}

	private async openConnection(): Promise<void> {
		if (this.closedByUser || !this.ticketReq) return;

		this.status = this.reconnectAttempt === 0 ? 'CONNECTING' : 'RECONNECTING';
		this.lastError = null;

		try {
			const res = await apiFetch<{ ticket: string; expires_in: number; room: string }>('/ws/ticket', {
				method: 'POST',
				body: this.ticketReq,
				deviceToken: this.deviceToken
			});

			if (this.closedByUser) return;

			const wsURL = `${getWSBaseURL()}/ws?ticket=${encodeURIComponent(res.ticket)}`;
			const ws = new WebSocket(wsURL);
			this.socket = ws;

			ws.onopen = () => {
				this.status = 'CONNECTED';
				this.reconnectAttempt = 0;
				this.lastError = null;
			};

			ws.onmessage = (ev) => {
				try {
					const env = JSON.parse(String(ev.data)) as EventEnvelope;
					this.onEvent?.(env);
				} catch {
					// ignore malformed frames
				}
			};

			ws.onerror = () => {
				this.lastError = 'WebSocket connection error';
			};

			ws.onclose = () => {
				this.socket = null;
				if (!this.closedByUser) {
					this.scheduleReconnect();
				} else {
					this.status = 'DISCONNECTED';
				}
			};
		} catch (err) {
			this.lastError = err instanceof Error ? err.message : 'Failed to request WS ticket';
			this.scheduleReconnect();
		}
	}

	private scheduleReconnect(): void {
		if (this.closedByUser) return;
		this.status = 'RECONNECTING';
		const baseMs = Math.min(1000 * 2 ** this.reconnectAttempt, 20000);
		const jitterMs = Math.floor(Math.random() * 600);
		this.reconnectAttempt++;
		this.reconnectTimer = setTimeout(() => {
			void this.openConnection();
		}, baseMs + jitterMs);
	}
}
