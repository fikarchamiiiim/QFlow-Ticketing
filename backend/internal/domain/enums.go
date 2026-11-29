package domain

// Role represents user or device authorization role across QFlow.
type Role string

const (
	RoleSuperAdmin    Role = "super_admin"
	RoleBranchAdmin   Role = "branch_admin"
	RoleCounterStaff  Role = "counter_staff"
	RoleKioskDevice   Role = "kiosk_device"
	RoleDisplayDevice Role = "display_device"
	RoleIoTHardware   Role = "iot_hardware"
	RoleVisitor       Role = "visitor"
)

// CounterStatus represents the operational state of a service counter.
type CounterStatus string

const (
	CounterStatusOpen   CounterStatus = "OPEN"
	CounterStatusPaused CounterStatus = "PAUSED"
	CounterStatusClosed CounterStatus = "CLOSED"
)

// IsValid checks whether CounterStatus is a recognized value.
func (s CounterStatus) IsValid() bool {
	switch s {
	case CounterStatusOpen, CounterStatusPaused, CounterStatusClosed:
		return true
	default:
		return false
	}
}

// TicketPriority represents the queue priority tier.
type TicketPriority string

const (
	PriorityEmergency TicketPriority = "EMERGENCY"
	PriorityPriority  TicketPriority = "PRIORITY"
	PriorityRegular   TicketPriority = "REGULAR"
)

// IsValid checks whether TicketPriority is a recognized priority tier.
func (p TicketPriority) IsValid() bool {
	switch p {
	case PriorityEmergency, PriorityPriority, PriorityRegular:
		return true
	default:
		return false
	}
}

// TicketStatus represents the lifecycle state of a queue ticket.
type TicketStatus string

const (
	StatusWaiting     TicketStatus = "WAITING"
	StatusCalled      TicketStatus = "CALLED"
	StatusServing     TicketStatus = "SERVING"
	StatusHold        TicketStatus = "HOLD"
	StatusSkipped     TicketStatus = "SKIPPED"
	StatusCompleted   TicketStatus = "COMPLETED"
	StatusTransferred TicketStatus = "TRANSFERRED"
	StatusCancelled   TicketStatus = "CANCELLED"
)

// JourneyStatus represents the lifecycle state of a multi-stage visitor journey.
type JourneyStatus string

const (
	JourneyActive    JourneyStatus = "ACTIVE"
	JourneyCompleted JourneyStatus = "COMPLETED"
	JourneyCancelled JourneyStatus = "CANCELLED"
)

// ActorType identifies who triggered a ticket audit event.
type ActorType string

const (
	ActorUser   ActorType = "USER"
	ActorKiosk  ActorType = "KIOSK"
	ActorIoT    ActorType = "IOT"
	ActorSystem ActorType = "SYSTEM"
)

// DeviceType identifies the kind of hardware or web kiosk/display device.
type DeviceType string

const (
	DeviceCounterDisplay DeviceType = "COUNTER_DISPLAY"
	DeviceCounterButton  DeviceType = "COUNTER_BUTTON"
	DeviceKioskPrinter   DeviceType = "KIOSK_PRINTER"
	DeviceKioskButton    DeviceType = "KIOSK_BUTTON"
	DeviceKioskWeb       DeviceType = "KIOSK_DEVICE"
	DeviceDisplayWeb     DeviceType = "DISPLAY_DEVICE"
)

// DeviceStatus represents online/offline presence of a device.
type DeviceStatus string

const (
	DeviceOnline  DeviceStatus = "ONLINE"
	DeviceOffline DeviceStatus = "OFFLINE"
)
