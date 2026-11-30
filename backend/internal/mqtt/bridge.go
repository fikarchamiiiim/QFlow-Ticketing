package mqtt

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/metrics"
	"github.com/qflow/backend/internal/service"
)

type counterCommandMsg struct {
	DeviceUID string `json:"device_uid"`
	EventID   string `json:"event_id"`
	Action    string `json:"action"`
	TS        int64  `json:"ts"`
}

type kioskButtonMsg struct {
	DeviceUID   string `json:"device_uid"`
	EventID     string `json:"event_id"`
	ServiceCode string `json:"service_code"`
	ServiceID   string `json:"service_id"`
	Priority    string `json:"priority"`
}

type deviceStatusMsg struct {
	Status          string `json:"status"`
	FirmwareVersion string `json:"fw_version"`
}

type deviceHeartbeatMsg struct {
	RSSI            int    `json:"rssi"`
	UptimeSec       int64  `json:"uptime_sec"`
	FreeHeap        int64  `json:"free_heap"`
	FirmwareVersion string `json:"fw_version"`
}

const mqttOutboxSize = 256

type outboundPublish struct {
	topic     string
	retained  bool
	topicKind string
	payload   []byte
}

// Bridge connects Go services to the Eclipse Mosquitto MQTT broker using Paho MQTT.
type Bridge struct {
	client     pahomqtt.Client
	queueSvc   *service.QueueService
	store      domain.QueueStore
	deviceRepo domain.DeviceRepository
	dedup      domain.IoTDedupStore
	events     domain.EventPublisher
	logger     *slog.Logger
	ctx        context.Context
	cancel     context.CancelFunc
	outbox     chan outboundPublish
	wg         sync.WaitGroup
}

// BridgeConfig configures the backend MQTT client connection.
type BridgeConfig struct {
	BrokerURL string
	ClientID  string
	Username  string
	Password  string
}

func NewBridge(
	cfg BridgeConfig,
	queueSvc *service.QueueService,
	store domain.QueueStore,
	deviceRepo domain.DeviceRepository,
	dedup domain.IoTDedupStore,
	events domain.EventPublisher,
	logger *slog.Logger,
) (*Bridge, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.ClientID == "" {
		cfg.ClientID = "qflow-backend-" + uuid.NewString()[:8]
	}

	bridgeCtx, bridgeCancel := context.WithCancel(context.Background())
	b := &Bridge{
		queueSvc:   queueSvc,
		store:      store,
		deviceRepo: deviceRepo,
		dedup:      dedup,
		events:     events,
		logger:     logger,
		ctx:        bridgeCtx,
		cancel:     bridgeCancel,
		outbox:     make(chan outboundPublish, mqttOutboxSize),
	}

	opts := pahomqtt.NewClientOptions().
		AddBroker(cfg.BrokerURL).
		SetClientID(cfg.ClientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetPingTimeout(10 * time.Second).
		SetOrderMatters(false)

	if cfg.Username != "" {
		opts.SetUsername(cfg.Username)
		opts.SetPassword(cfg.Password)
	}

	opts.SetOnConnectHandler(func(c pahomqtt.Client) {
		b.logger.Info("MQTT bridge connected", "broker", cfg.BrokerURL)
		subs := map[string]byte{
			SubCounterCommand:  1,
			SubKioskButton:     1,
			SubDeviceStatus:    1,
			SubDeviceHeartbeat: 0,
		}
		tok := c.SubscribeMultiple(subs, b.routeMessage)
		if !tok.WaitTimeout(5 * time.Second) {
			b.logger.Error("MQTT subscribe timeout")
		} else if tok.Error() != nil {
			b.logger.Error("MQTT subscribe error", "error", tok.Error())
		}
	})

	opts.SetConnectionLostHandler(func(_ pahomqtt.Client, err error) {
		b.logger.Warn("MQTT bridge connection lost", "error", err)
	})

	client := pahomqtt.NewClient(opts)
	b.client = client
	token := client.Connect()
	if !token.WaitTimeout(5 * time.Second) {
		client.Disconnect(250)
		bridgeCancel()
		return nil, domain.NewAppError(domain.ErrCodeInternal, "MQTT connect timeout", nil)
	}
	if err := token.Error(); err != nil {
		client.Disconnect(250)
		bridgeCancel()
		return nil, err
	}

	b.wg.Add(1)
	go b.runOutbox()

	return b, nil
}

// IsConnected reports whether the MQTT client currently has an active broker connection.
func (b *Bridge) IsConnected() bool {
	return b.client != nil && b.client.IsConnected()
}

// Close cancels bridge message contexts and disconnects the MQTT client cleanly.
func (b *Bridge) Close() {
	if b.cancel != nil {
		b.cancel()
	}
	b.wg.Wait()
	if b.client != nil {
		b.client.Disconnect(500)
	}
}

func (b *Bridge) runOutbox() {
	defer b.wg.Done()
	for {
		select {
		case <-b.ctx.Done():
			return
		case msg := <-b.outbox:
			if b.client == nil || !b.client.IsConnected() {
				continue
			}
			tok := b.client.Publish(msg.topic, 1, msg.retained, msg.payload)
			if !tok.WaitTimeout(3 * time.Second) {
				b.logger.Warn("MQTT publish timeout", "topic", msg.topic)
				continue
			}
			if tok.Error() != nil {
				b.logger.Warn("MQTT publish error", "topic", msg.topic, "error", tok.Error())
				continue
			}
			metrics.RecordMQTTMessage("outbound", msg.topicKind)
		}
	}
}

func (b *Bridge) enqueuePublish(msg outboundPublish) error {
	if b.client == nil || !b.client.IsConnected() {
		return nil
	}
	select {
	case <-b.ctx.Done():
		return b.ctx.Err()
	case b.outbox <- msg:
		return nil
	default:
		b.logger.Warn("MQTT outbox full, dropping publish", "topic", msg.topic)
		return nil
	}
}

// PublishCounterDisplay publishes a retained QoS 1 payload to the physical counter LED/OLED display.
func (b *Bridge) PublishCounterDisplay(branchCode, counterCode string, payload domain.CounterDisplayPayload) error {
	if b.client == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return b.enqueuePublish(outboundPublish{
		topic:     CounterDisplayTopic(branchCode, counterCode),
		retained:  true,
		topicKind: "display",
		payload:   raw,
	})
}

// PublishKioskPrint publishes a QoS 1 thermal slip payload to a kiosk printer device.
func (b *Bridge) PublishKioskPrint(branchCode, deviceUID string, payload domain.KioskPrintPayload) error {
	if b.client == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return b.enqueuePublish(outboundPublish{
		topic:     KioskPrintTopic(branchCode, deviceUID),
		retained:  false,
		topicKind: "print",
		payload:   raw,
	})
}

func (b *Bridge) routeMessage(_ pahomqtt.Client, msg pahomqtt.Message) {
	parts := strings.Split(msg.Topic(), "/")
	// qflow/{branchCode}/{kind}/{id}/{leaf}
	if len(parts) != 5 || parts[0] != "qflow" {
		return
	}

	branchCode := strings.ToUpper(parts[1])
	kind := parts[2]
	entityID := parts[3]
	leaf := parts[4]
	metrics.RecordMQTTMessage("inbound", kind+"_"+leaf)

	baseCtx := b.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
	defer cancel()

	switch {
	case kind == "counter" && leaf == "command":
		b.handleCounterCommand(ctx, branchCode, entityID, msg.Payload())
	case kind == "kiosk" && leaf == "button":
		b.handleKioskButton(ctx, branchCode, entityID, msg.Payload())
	case kind == "device" && leaf == "status":
		b.handleDeviceStatus(ctx, branchCode, entityID, msg.Payload())
	case kind == "device" && leaf == "heartbeat":
		b.handleDeviceHeartbeat(ctx, branchCode, entityID, msg.Payload())
	}
}

func (b *Bridge) handleCounterCommand(ctx context.Context, branchCode, counterCode string, raw []byte) {
	var cmd counterCommandMsg
	if err := json.Unmarshal(raw, &cmd); err != nil {
		b.logger.Warn("invalid mqtt counter command payload", "error", err)
		return
	}
	if strings.TrimSpace(cmd.EventID) == "" {
		b.logger.Warn("rejected mqtt counter command without event_id", "counter", counterCode)
		return
	}
	if cmd.DeviceUID == "" {
		cmd.DeviceUID = "iot-" + counterCode
	}
	if b.dedup != nil {
		ok, err := b.dedup.CheckAndMark(ctx, cmd.DeviceUID, cmd.EventID)
		if err != nil {
			b.logger.Warn("iot dedup error", "error", err)
			return
		}
		if !ok {
			b.logger.Info("deduplicated iot counter command", "device_uid", cmd.DeviceUID, "event_id", cmd.EventID)
			return
		}
	}

	branch, err := b.store.GetBranchByCode(ctx, branchCode)
	if err != nil {
		b.logger.Warn("mqtt command unknown branch", "branch_code", branchCode, "error", err)
		return
	}
	counters, err := b.store.ListCountersByBranch(ctx, branch.ID)
	if err != nil {
		b.logger.Warn("mqtt command list counters failed", "error", err)
		return
	}

	var target *domain.Counter
	normCode := strings.ToUpper(counterCode)
	for i := range counters {
		if strings.ToUpper(counters[i].Code) == normCode {
			target = &counters[i]
			break
		}
	}
	if target == nil {
		b.logger.Warn("mqtt command counter not found", "branch_code", branchCode, "counter_code", counterCode)
		return
	}

	actor := &domain.Actor{
		BranchID: &branch.ID,
		Role:     domain.RoleIoTHardware,
		Username: cmd.DeviceUID,
		IsDevice: true,
	}

	switch strings.ToUpper(strings.TrimSpace(cmd.Action)) {
	case "CALL_NEXT":
		if _, err := b.queueSvc.CallNextTicket(ctx, actor, target.ID); err != nil {
			b.logger.Info("mqtt CALL_NEXT rejected", "counter", counterCode, "error", err)
		}
	case "RECALL":
		if target.CurrentTicketID != nil {
			if _, err := b.queueSvc.RecallTicket(ctx, actor, *target.CurrentTicketID); err != nil {
				b.logger.Info("mqtt RECALL rejected", "counter", counterCode, "error", err)
			}
		}
	case "SKIP":
		if target.CurrentTicketID != nil {
			if _, err := b.queueSvc.SkipTicket(ctx, actor, *target.CurrentTicketID); err != nil {
				b.logger.Info("mqtt SKIP rejected", "counter", counterCode, "error", err)
			}
		}
	default:
		b.logger.Warn("unknown mqtt counter action", "action", cmd.Action)
	}
}

func (b *Bridge) handleKioskButton(ctx context.Context, branchCode, deviceUID string, raw []byte) {
	var btn kioskButtonMsg
	if err := json.Unmarshal(raw, &btn); err != nil {
		b.logger.Warn("invalid mqtt kiosk button payload", "error", err)
		return
	}
	if strings.TrimSpace(btn.EventID) == "" {
		b.logger.Warn("rejected mqtt kiosk button without event_id", "device_uid", deviceUID)
		return
	}
	if b.dedup != nil {
		ok, err := b.dedup.CheckAndMark(ctx, deviceUID, btn.EventID)
		if err != nil {
			b.logger.Warn("iot dedup error", "error", err)
			return
		}
		if !ok {
			b.logger.Info("deduplicated iot kiosk button", "device_uid", deviceUID, "event_id", btn.EventID)
			return
		}
	}

	branch, err := b.store.GetBranchByCode(ctx, branchCode)
	if err != nil {
		b.logger.Warn("mqtt kiosk button unknown branch", "branch_code", branchCode, "error", err)
		return
	}

	var svcID uuid.UUID
	if btn.ServiceID != "" {
		parsed, err := uuid.Parse(btn.ServiceID)
		if err == nil {
			svcID = parsed
		}
	}
	if svcID == uuid.Nil {
		services, err := b.store.ListServicesByBranch(ctx, branch.ID)
		if err != nil || len(services) == 0 {
			b.logger.Warn("mqtt kiosk button no services available", "branch_code", branchCode)
			return
		}
		for _, svc := range services {
			if btn.ServiceCode != "" && strings.EqualFold(svc.Code, btn.ServiceCode) {
				svcID = svc.ID
				break
			}
		}
		if svcID == uuid.Nil {
			for _, svc := range services {
				if svc.IsActive {
					svcID = svc.ID
					break
				}
			}
		}
	}

	prio := domain.TicketPriority(strings.ToUpper(strings.TrimSpace(btn.Priority)))
	if !prio.IsValid() {
		prio = domain.PriorityRegular
	}

	actor := &domain.Actor{
		BranchID: &branch.ID,
		Role:     domain.RoleKioskDevice,
		Username: deviceUID,
		IsDevice: true,
	}
	if _, err := b.queueSvc.IssueTicket(ctx, actor, branchCode, service.IssueTicketInput{
		ServiceID:      svcID,
		Priority:       prio,
		PrintDeviceUID: deviceUID,
	}); err != nil {
		b.logger.Warn("mqtt kiosk IssueTicket failed", "device_uid", deviceUID, "error", err)
	}
}

func (b *Bridge) handleDeviceStatus(ctx context.Context, branchCode, deviceUID string, raw []byte) {
	status := domain.DeviceOffline
	var fw *string

	var msg deviceStatusMsg
	if err := json.Unmarshal(raw, &msg); err == nil && msg.Status != "" {
		if strings.EqualFold(strings.TrimSpace(msg.Status), "ONLINE") {
			status = domain.DeviceOnline
		}
		if msg.FirmwareVersion != "" {
			fw = &msg.FirmwareVersion
		}
	} else if strings.EqualFold(strings.TrimSpace(string(raw)), "ONLINE") {
		status = domain.DeviceOnline
	}

	now := time.Now().UTC()
	if b.deviceRepo != nil {
		if err := b.deviceRepo.UpdatePresence(ctx, deviceUID, status, now, fw, nil); err != nil {
			b.logger.Warn("failed to update device presence", "device_uid", deviceUID, "error", err)
		}
	}

	b.broadcastDeviceStatus(ctx, branchCode, deviceUID, status, nil)
}

func (b *Bridge) handleDeviceHeartbeat(ctx context.Context, branchCode, deviceUID string, raw []byte) {
	var hb deviceHeartbeatMsg
	if err := json.Unmarshal(raw, &hb); err != nil {
		return
	}

	telemetry := map[string]any{
		"rssi":       hb.RSSI,
		"uptime_sec": hb.UptimeSec,
		"free_heap":  hb.FreeHeap,
		"fw_version": hb.FirmwareVersion,
	}
	var fw *string
	if hb.FirmwareVersion != "" {
		fw = &hb.FirmwareVersion
	}

	now := time.Now().UTC()
	if b.deviceRepo != nil {
		if err := b.deviceRepo.UpdatePresence(ctx, deviceUID, domain.DeviceOnline, now, fw, telemetry); err != nil {
			b.logger.Warn("failed to update device heartbeat presence", "device_uid", deviceUID, "error", err)
		}
	}

	b.broadcastDeviceStatus(ctx, branchCode, deviceUID, domain.DeviceOnline, telemetry)
}

func (b *Bridge) broadcastDeviceStatus(
	ctx context.Context,
	branchCode, deviceUID string,
	status domain.DeviceStatus,
	telemetry map[string]any,
) {
	if b.events == nil || b.store == nil {
		return
	}
	branch, err := b.store.GetBranchByCode(ctx, branchCode)
	if err != nil {
		return
	}

	if b.deviceRepo != nil {
		if dev, findErr := b.deviceRepo.FindByUID(ctx, deviceUID); findErr == nil && dev != nil && dev.BranchID != branch.ID {
			b.logger.Warn("rejected cross-branch mqtt device status broadcast", "device_uid", deviceUID, "topic_branch", branchCode)
			return
		}
		if devices, listErr := b.deviceRepo.ListByBranch(ctx, branch.ID); listErr == nil {
			online := 0
			for _, d := range devices {
				if d.Status == domain.DeviceOnline {
					online++
				}
			}
			metrics.SetIoTDevicesOnline(branch.ID.String(), online)
		}
	}

	payload := map[string]any{
		"device_uid": deviceUID,
		"status":     status,
	}
	if telemetry != nil {
		payload["telemetry"] = telemetry
	}

	_ = b.events.PublishBranchEvent(ctx, branch.ID, []string{
		"branch:" + branch.ID.String() + ":staff",
	}, domain.EventEnvelope{
		EventID:   "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		Type:      domain.EventIoTDeviceStatus,
		BranchID:  branch.ID.String(),
		Timestamp: time.Now(),
		Version:   1,
		Payload:   payload,
	})
}
