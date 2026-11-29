package mqtt

import "fmt"

// MQTT topic patterns and builders aligned with docs/02-system-architecture-and-tech-spec.md.
const (
	SubCounterCommand  = "qflow/+/counter/+/command"
	SubKioskButton     = "qflow/+/kiosk/+/button"
	SubDeviceStatus    = "qflow/+/device/+/status"
	SubDeviceHeartbeat = "qflow/+/device/+/heartbeat"
)

func CounterDisplayTopic(branchCode, counterCode string) string {
	return fmt.Sprintf("qflow/%s/counter/%s/display", branchCode, counterCode)
}

func CounterCommandTopic(branchCode, counterCode string) string {
	return fmt.Sprintf("qflow/%s/counter/%s/command", branchCode, counterCode)
}

func KioskButtonTopic(branchCode, deviceUID string) string {
	return fmt.Sprintf("qflow/%s/kiosk/%s/button", branchCode, deviceUID)
}

func KioskPrintTopic(branchCode, deviceUID string) string {
	return fmt.Sprintf("qflow/%s/kiosk/%s/print", branchCode, deviceUID)
}

func DeviceStatusTopic(branchCode, deviceUID string) string {
	return fmt.Sprintf("qflow/%s/device/%s/status", branchCode, deviceUID)
}

func DeviceHeartbeatTopic(branchCode, deviceUID string) string {
	return fmt.Sprintf("qflow/%s/device/%s/heartbeat", branchCode, deviceUID)
}
