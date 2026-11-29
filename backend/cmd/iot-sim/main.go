package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/joho/godotenv"
	"github.com/qflow/backend/internal/domain"
	qmqtt "github.com/qflow/backend/internal/mqtt"
)

type simCounterNode struct {
	Code       string
	DeviceUID  string
	Client     pahomqtt.Client
	RawConnMu  sync.Mutex
	RawConn    net.Conn
	CurrentNum string
	Status     string
	Priority   string
}

func main() {
	_ = godotenv.Load(".env", "../.env")

	defaultBroker := os.Getenv("MQTT_BROKER_URL")
	if defaultBroker == "" {
		defaultBroker = "tcp://localhost:1883"
	}

	brokerURL := flag.String("broker", defaultBroker, "MQTT broker URL")
	branchCode := flag.String("branch", "RS-PUSAT", "Branch code")
	onceCmd := flag.String("once-cmd", "", "Run single command non-interactively (e.g. 'k', '1', 'r1', 's1') and exit")
	simulateDup := flag.Bool("simulate-dup", false, "Send the same event_id twice to verify Redis deduplication")
	simulateLWT := flag.Bool("simulate-lwt", false, "Drop C1 TCP socket ungracefully to trigger Mosquitto LWT OFFLINE")
	flag.Parse()

	branch := strings.ToUpper(strings.TrimSpace(*branchCode))
	startedAt := time.Now()
	var eventSeq atomic.Int64

	var mu sync.Mutex
	nodes := []*simCounterNode{
		{Code: "C1", DeviceUID: "esp32-c1-01", CurrentNum: "---", Status: "IDLE"},
		{Code: "C2", DeviceUID: "esp32-c2-01", CurrentNum: "---", Status: "IDLE"},
		{Code: "C3", DeviceUID: "esp32-c3-01", CurrentNum: "---", Status: "IDLE"},
	}

	// Connect virtual counters
	for _, n := range nodes {
		if err := connectCounterNode(n, *brokerURL, branch, &mu); err != nil {
			fmt.Printf("[ERROR] connect %s (%s): %v\n", n.DeviceUID, n.Code, err)
			os.Exit(1)
		}
	}

	// Connect virtual kiosk button & thermal printer
	kioskUID := "kiosk-sim-01"
	kioskClient, err := connectKioskNode(*brokerURL, branch, kioskUID)
	if err != nil {
		fmt.Printf("[ERROR] connect %s: %v\n", kioskUID, err)
		os.Exit(1)
	}

	// Periodic 30s heartbeat
	stopHB := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopHB:
				return
			case <-ticker.C:
				uptime := int64(time.Since(startedAt).Seconds())
				for _, n := range nodes {
					if n.Client != nil && n.Client.IsConnected() {
						publishHeartbeat(n.Client, branch, n.DeviceUID, uptime)
					}
				}
				if kioskClient.IsConnected() {
					publishHeartbeat(kioskClient, branch, kioskUID, uptime)
				}
			}
		}
	}()

	printStatus := func() {
		mu.Lock()
		defer mu.Unlock()
		fmt.Println("\n=== QFlow Virtual IoT Counter Displays ===")
		for _, n := range nodes {
			fmt.Printf("  [%s | %-11s] Ticket: %-8s Status: %-8s Priority: %s\n",
				n.Code, n.DeviceUID, n.CurrentNum, n.Status, n.Priority)
		}
		fmt.Println("==========================================")
	}

	sendCounterAction := func(idx int, action string, dup bool) {
		n := nodes[idx]
		evID := fmt.Sprintf("sim-%d-%d", idx+1, eventSeq.Add(1))
		payload, _ := json.Marshal(map[string]any{
			"device_uid": n.DeviceUID,
			"event_id":   evID,
			"action":     action,
			"ts":         time.Now().Unix(),
		})
		repeats := 1
		if dup {
			repeats = 2
		}
		for i := range repeats {
			tok := n.Client.Publish(qmqtt.CounterCommandTopic(branch, n.Code), 1, false, payload)
			tok.WaitTimeout(3 * time.Second)
			fmt.Printf("[TX -> %s] %s event_id=%s (attempt %d)\n", n.Code, action, evID, i+1)
		}
	}

	sendKioskButton := func(dup bool) {
		evID := fmt.Sprintf("kiosk-%d", eventSeq.Add(1))
		payload, _ := json.Marshal(map[string]any{
			"device_uid":   kioskUID,
			"event_id":     evID,
			"service_code": "PENDAFTARAN",
			"priority":     "REGULAR",
		})
		repeats := 1
		if dup {
			repeats = 2
		}
		for i := range repeats {
			tok := kioskClient.Publish(qmqtt.KioskButtonTopic(branch, kioskUID), 1, false, payload)
			tok.WaitTimeout(3 * time.Second)
			fmt.Printf("[TX -> KIOSK] BUTTON event_id=%s (attempt %d)\n", evID, i+1)
		}
	}

	dropCounterTCP := func(idx int) {
		n := nodes[idx]
		n.RawConnMu.Lock()
		conn := n.RawConn
		n.RawConnMu.Unlock()
		if conn != nil {
			_ = conn.Close()
			fmt.Printf("[LWT] Forced ungraceful TCP disconnect on %s (%s)\n", n.Code, n.DeviceUID)
		}
	}

	executeCmd := func(line string) {
		cmd := strings.TrimSpace(line)
		switch cmd {
		case "1":
			sendCounterAction(0, "CALL_NEXT", false)
		case "2":
			sendCounterAction(1, "CALL_NEXT", false)
		case "3":
			sendCounterAction(2, "CALL_NEXT", false)
		case "r1":
			sendCounterAction(0, "RECALL", false)
		case "r2":
			sendCounterAction(1, "RECALL", false)
		case "r3":
			sendCounterAction(2, "RECALL", false)
		case "s1":
			sendCounterAction(0, "SKIP", false)
		case "s2":
			sendCounterAction(1, "SKIP", false)
		case "s3":
			sendCounterAction(2, "SKIP", false)
		case "k":
			sendKioskButton(false)
		case "dup 1":
			sendCounterAction(0, "CALL_NEXT", true)
		case "dup k":
			sendKioskButton(true)
		case "drop 1":
			dropCounterTCP(0)
		case "status":
			printStatus()
		}
	}

	// Non-interactive CLI mode for automated demos/testing
	if *onceCmd != "" || *simulateDup || *simulateLWT {
		time.Sleep(300 * time.Millisecond)
		if *onceCmd != "" {
			if *simulateDup {
				if *onceCmd == "k" {
					sendKioskButton(true)
				} else {
					executeCmd("dup " + *onceCmd)
				}
			} else {
				executeCmd(*onceCmd)
			}
			time.Sleep(600 * time.Millisecond)
		}
		if *simulateLWT {
			dropCounterTCP(0)
			time.Sleep(500 * time.Millisecond)
		}
		printStatus()
		close(stopHB)
		for _, n := range nodes {
			if n.Client.IsConnected() {
				n.Client.Disconnect(200)
			}
		}
		kioskClient.Disconnect(200)
		return
	}

	fmt.Printf("QFlow IoT Simulator connected to %s (branch=%s)\n", *brokerURL, branch)
	fmt.Println("Commands: [1/2/3]=CallNext  [r1/r2/r3]=Recall  [s1/s2/s3]=Skip  [k]=KioskButton  [dup 1]=DupCmd  [drop 1]=LWT  [status]  [quit]")
	printStatus()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	inputCh := make(chan string)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			inputCh <- scanner.Text()
		}
		close(inputCh)
	}()

	shutdownSim := func() {
		fmt.Println("\nShutting down IoT simulator...")
		close(stopHB)
		for _, n := range nodes {
			if n.Client != nil && n.Client.IsConnected() {
				n.Client.Publish(qmqtt.DeviceStatusTopic(branch, n.DeviceUID), 1, true, "OFFLINE").WaitTimeout(time.Second)
				n.Client.Disconnect(200)
			}
		}
		if kioskClient != nil && kioskClient.IsConnected() {
			kioskClient.Publish(qmqtt.DeviceStatusTopic(branch, kioskUID), 1, true, "OFFLINE").WaitTimeout(time.Second)
			kioskClient.Disconnect(200)
		}
	}

	for {
		select {
		case <-sigCh:
			shutdownSim()
			return
		case line, ok := <-inputCh:
			if !ok {
				shutdownSim()
				return
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "quit" || trimmed == "exit" {
				shutdownSim()
				return
			}
			executeCmd(trimmed)
		}
	}
}

func connectCounterNode(node *simCounterNode, brokerURL, branch string, mu *sync.Mutex) error {
	u, err := url.Parse(brokerURL)
	if err != nil {
		return err
	}
	host := u.Host
	if host == "" {
		host = brokerURL
	}

	statusTopic := qmqtt.DeviceStatusTopic(branch, node.DeviceUID)
	displayTopic := qmqtt.CounterDisplayTopic(branch, node.Code)

	opts := pahomqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(node.DeviceUID).
		SetKeepAlive(5*time.Second).
		SetAutoReconnect(false).
		SetWill(statusTopic, "OFFLINE", 1, true).
		SetCustomOpenConnectionFn(func(_ *url.URL, _ pahomqtt.ClientOptions) (net.Conn, error) {
			c, err := net.DialTimeout("tcp", host, 5*time.Second)
			if err != nil {
				return nil, err
			}
			node.RawConnMu.Lock()
			node.RawConn = c
			node.RawConnMu.Unlock()
			return c, nil
		})

	client := pahomqtt.NewClient(opts)
	if tok := client.Connect(); !tok.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("mqtt connect timeout for %s", node.DeviceUID)
	} else if tok.Error() != nil {
		return tok.Error()
	}
	node.Client = client

	client.Publish(statusTopic, 1, true, `{"status":"ONLINE","fw_version":"v1.0.0-sim"}`).WaitTimeout(3 * time.Second)
	if tok := client.Subscribe(displayTopic, 1, func(_ pahomqtt.Client, msg pahomqtt.Message) {
		var dp domain.CounterDisplayPayload
		if err := json.Unmarshal(msg.Payload(), &dp); err != nil {
			return
		}
		mu.Lock()
		node.CurrentNum = dp.TicketNumber
		node.Status = dp.Status
		node.Priority = dp.Priority
		mu.Unlock()
		fmt.Printf("\n[OLED %s] Ticket=%s Status=%s Blink=%v\n", node.Code, dp.TicketNumber, dp.Status, dp.Blink)
	}); !tok.WaitTimeout(3 * time.Second) {
		return fmt.Errorf("mqtt subscribe timeout for %s", displayTopic)
	} else if tok.Error() != nil {
		return tok.Error()
	}
	return nil
}

func connectKioskNode(brokerURL, branch, uid string) (pahomqtt.Client, error) {
	statusTopic := qmqtt.DeviceStatusTopic(branch, uid)
	printTopic := qmqtt.KioskPrintTopic(branch, uid)

	opts := pahomqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(uid).
		SetKeepAlive(10*time.Second).
		SetWill(statusTopic, "OFFLINE", 1, true)

	client := pahomqtt.NewClient(opts)
	if tok := client.Connect(); !tok.WaitTimeout(5 * time.Second) {
		return nil, fmt.Errorf("mqtt connect timeout for %s", uid)
	} else if tok.Error() != nil {
		return nil, tok.Error()
	}

	client.Publish(statusTopic, 1, true, `{"status":"ONLINE","fw_version":"v1.0.0-sim"}`).WaitTimeout(3 * time.Second)
	if tok := client.Subscribe(printTopic, 1, func(_ pahomqtt.Client, msg pahomqtt.Message) {
		var p domain.KioskPrintPayload
		if err := json.Unmarshal(msg.Payload(), &p); err != nil {
			return
		}
		printReceiptASCII(p)
	}); !tok.WaitTimeout(3 * time.Second) {
		return nil, fmt.Errorf("mqtt subscribe timeout for %s", printTopic)
	} else if tok.Error() != nil {
		return nil, tok.Error()
	}
	return client, nil
}

func publishHeartbeat(client pahomqtt.Client, branch, uid string, uptime int64) {
	raw, _ := json.Marshal(map[string]any{
		"rssi":       -54,
		"uptime_sec": uptime,
		"free_heap":  194560,
		"fw_version": "v1.0.0-sim",
	})
	client.Publish(qmqtt.DeviceHeartbeatTopic(branch, uid), 0, false, raw)
}

func printReceiptASCII(p domain.KioskPrintPayload) {
	fmt.Println("\n+--------------------------------------+")
	fmt.Println("|       QFLOW SMART TICKETING          |")
	fmt.Println("+--------------------------------------+")
	fmt.Printf("| Nomor    : %-25s |\n", p.TicketNumber)
	fmt.Printf("| Layanan  : %-25s |\n", p.ServiceName)
	fmt.Printf("| Prioritas: %-25s |\n", p.Priority)
	fmt.Printf("| Estimasi : ~%d menit%-17s |\n", p.ETAMinutes, "")
	fmt.Println("|                                      |")
	fmt.Println("|  [####  ##  ####]   QR TRACKER       |")
	fmt.Println("|  [##  ####    ##]   " + truncateStr(p.QRURL, 17) + " |")
	fmt.Println("|  [####  ##  ####]                    |")
	fmt.Printf("| URL: %-31s |\n", truncateStr(p.QRURL, 31))
	fmt.Println("+--------------------------------------+")
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s + strings.Repeat(" ", maxLen-len(s))
	}
	return s[:maxLen]
}
