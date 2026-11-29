export type Role =
	| 'super_admin'
	| 'branch_admin'
	| 'counter_staff'
	| 'kiosk_device'
	| 'display_device'
	| 'iot_hardware'
	| 'visitor';

export type CounterStatus = 'OPEN' | 'PAUSED' | 'CLOSED';
export type TicketPriority = 'EMERGENCY' | 'PRIORITY' | 'REGULAR';
export type TicketStatus =
	| 'WAITING'
	| 'CALLED'
	| 'SERVING'
	| 'HOLD'
	| 'SKIPPED'
	| 'COMPLETED'
	| 'TRANSFERRED'
	| 'CANCELLED';

export interface APIEnvelope<T> {
	data: T;
	meta: {
		timestamp: string;
		request_id: string;
	};
}

export interface APIErrorPayload {
	error: {
		code: string;
		message: string;
		details?: Record<string, unknown>;
	};
}

export interface Branch {
	id: string;
	code: string;
	name: string;
	address: string;
	timezone: string;
	max_recall: number;
	recall_cooldown_seconds: number;
	requeue_grace_minutes: number;
	is_active: boolean;
}

export interface Service {
	id: string;
	branch_id: string;
	code: string;
	name: string;
	prefix: string;
	avg_service_seconds: number;
	priority_ratio_limit: number;
	open_time: string;
	close_time: string;
	is_active: boolean;
}

export interface Counter {
	id: string;
	branch_id: string;
	code: string;
	name: string;
	status: CounterStatus;
	assigned_user_id?: string;
	current_ticket_id?: string;
	service_ids: string[];
}

export interface User {
	id: string;
	branch_id?: string;
	username: string;
	full_name: string;
	role: Role;
	is_active: boolean;
}

export interface Ticket {
	id: string;
	branch_id: string;
	journey_id: string;
	service_id: string;
	counter_id?: string;
	transferred_from_ticket_id?: string;
	queue_date: string;
	sequence_number: number;
	ticket_number: string;
	priority: TicketPriority;
	status: TicketStatus;
	recall_count: number;
	hold_reason?: string;
	last_called_at?: string;
	called_at?: string;
	serving_started_at?: string;
	held_at?: string;
	resumed_at?: string;
	skipped_at?: string;
	requeued_at?: string;
	completed_at?: string;
	service_duration_seconds?: number;
	created_at: string;
	updated_at: string;
}

export interface KioskServiceMenuItem extends Service {
	is_open_now: boolean;
	waiting_count: number;
	eta_seconds: number;
	eta_minutes: number;
}

export interface KioskMenuResult {
	branch: Branch;
	services: KioskServiceMenuItem[];
}

export interface IssuedTicketResult {
	ticket: Ticket;
	journey: {
		id: string;
		tracking_token: string;
		status: string;
		track_url: string;
	};
	service: Service;
	queue_position: number;
	eta_seconds: number;
	eta_minutes: number;
}

export interface CounterSnapshot {
	counter: Counter;
	current_ticket?: Ticket;
	service_code?: string;
	service_name?: string;
}

export interface ServiceWaitingSummary {
	service_id: string;
	service_code: string;
	service_name: string;
	prefix: string;
	waiting_count: number;
	eta_seconds: number;
	eta_minutes: number;
}

export interface RecentCallItem {
	ticket_id: string;
	ticket_number: string;
	priority: TicketPriority;
	status: TicketStatus;
	counter_id: string;
	counter_code: string;
	counter_name: string;
	service_name: string;
	called_at: string;
}

export interface DisplaySnapshot {
	branch: Branch;
	counters: CounterSnapshot[];
	waiting_counts_by_service: ServiceWaitingSummary[];
	recent_calls: RecentCallItem[];
	waiting_tickets?: Ticket[];
	held_tickets?: Ticket[];
	skipped_tickets?: Ticket[];
}

export interface JourneyStage {
	ticket: Ticket;
	service_name: string;
	service_code: string;
	counter_code?: string;
	counter_name?: string;
}

export interface JourneyTrackResult {
	journey: {
		id: string;
		branch_id: string;
		tracking_token: string;
		status: string;
		started_at: string;
		completed_at?: string;
	};
	branch: Branch;
	active_stage?: JourneyStage;
	queue_position: number;
	eta_seconds: number;
	eta_minutes: number;
	stages: JourneyStage[];
}

export interface EventEnvelope<T = Record<string, unknown>> {
	event_id: string;
	type: string;
	branch_id: string;
	timestamp: string;
	version: number;
	payload: T;
}

export interface HourlyBucket {
	hour: number;
	count: number;
}

export interface CounterPerformance {
	counter_id: string;
	counter_code: string;
	counter_name: string;
	tickets_served: number;
	avg_service_seconds: number;
}

export interface ServiceAnalyticsBreakdown {
	service_id: string;
	service_code: string;
	service_name: string;
	total_tickets: number;
	completed_tickets: number;
	skipped_tickets: number;
	avg_wait_seconds: number;
	avg_service_seconds: number;
}

export interface AnalyticsSummary {
	branch_id: string;
	from: string;
	to: string;
	total_tickets: number;
	completed_tickets: number;
	skipped_tickets: number;
	cancelled_tickets: number;
	waiting_tickets: number;
	no_show_rate_percent: number;
	avg_wait_seconds: number;
	avg_service_seconds: number;
	hourly_distribution: HourlyBucket[];
	counter_performance: CounterPerformance[];
	service_breakdown: ServiceAnalyticsBreakdown[];
}

export type DeviceType =
	| 'COUNTER_DISPLAY'
	| 'COUNTER_BUTTON'
	| 'KIOSK_PRINTER'
	| 'KIOSK_BUTTON'
	| 'KIOSK_DEVICE'
	| 'DISPLAY_DEVICE';

export interface IoTDevice {
	id: string;
	branch_id: string;
	device_uid: string;
	device_type: DeviceType;
	counter_id?: string;
	status: 'ONLINE' | 'OFFLINE';
	firmware_version?: string;
	last_seen_at?: string;
	telemetry?: Record<string, unknown>;
	created_at: string;
	updated_at: string;
}

export interface RegisterDeviceResult {
	device: IoTDevice;
	auth_secret: string;
}
