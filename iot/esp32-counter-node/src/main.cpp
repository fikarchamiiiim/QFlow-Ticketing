#include <Arduino.h>
#include <WiFi.h>
#include <PubSubClient.h>
#include <ArduinoJson.h>
#include <Wire.h>
#include <Adafruit_GFX.h>
#include <Adafruit_SSD1306.h>
#include <time.h>

// ============================================================================
// QFlow ESP32 Counter Node Blueprint Firmware (PlatformIO)
// ============================================================================
// Hardware:
//   - ESP32 DevKit V1
//   - OLED SSD1306 128x64 I2C (SDA=GPIO21, SCL=GPIO22)
//   - 3x Tactile Push Buttons (active LOW with INPUT_PULLUP):
//       GPIO 12 -> CALL_NEXT
//       GPIO 13 -> RECALL
//       GPIO 14 -> SKIP
//   - Active Buzzer: GPIO 27
//   - Status LED (built-in): GPIO 2
// ============================================================================

// --- Configuration (replace with your environment values) ---
static const char* WIFI_SSID     = "YOUR_WIFI_SSID";
static const char* WIFI_PASSWORD = "YOUR_WIFI_PASSWORD";

static const char* MQTT_HOST     = "192.168.1.100";
static const uint16_t MQTT_PORT  = 1883;
static const char* BRANCH_CODE   = "RS-PUSAT";
static const char* COUNTER_CODE  = "C1";
static const char* DEVICE_UID    = "esp32-c1-01";
static const char* DEVICE_SECRET = "dev-secret-123";
static const char* FW_VERSION    = "1.0.0";

// --- Pin Definitions ---
static const int PIN_BTN_NEXT   = 12;
static const int PIN_BTN_RECALL = 13;
static const int PIN_BTN_SKIP   = 14;
static const int PIN_BUZZER     = 27;
static const int PIN_LED_STATUS = 2;

// --- Display ---
#define SCREEN_WIDTH 128
#define SCREEN_HEIGHT 64
Adafruit_SSD1306 display(SCREEN_WIDTH, SCREEN_HEIGHT, &Wire, -1);

WiFiClient wifiClient;
PubSubClient mqttClient(wifiClient);

// --- Topics ---
String topicDisplay;
String topicCommand;
String topicStatus;
String topicHeartbeat;

// --- State ---
String currentTicket   = "---";
String currentStatus   = "IDLE";
String currentPriority = "";
bool shouldBlink       = false;

unsigned long lastReconnectAttemptMs = 0;
unsigned long lastHeartbeatMs        = 0;
unsigned long lastLedToggleMs        = 0;
unsigned long buzzerOffAtMs          = 0;
uint32_t eventCounter                = 0;

struct DebouncedButton {
  int pin;
  const char* action;
  int lastReading;
  int stableState;
  unsigned long lastDebounceMs;
};

DebouncedButton buttons[3] = {
  {PIN_BTN_NEXT,   "CALL_NEXT", HIGH, HIGH, 0},
  {PIN_BTN_RECALL, "RECALL",    HIGH, HIGH, 0},
  {PIN_BTN_SKIP,   "SKIP",      HIGH, HIGH, 0},
};
static const unsigned long DEBOUNCE_DELAY_MS = 50;

void renderOLED() {
  display.clearDisplay();
  display.setTextColor(SSD1306_WHITE);

  display.setTextSize(1);
  display.setCursor(0, 0);
  display.printf("%s | LOKET %s", BRANCH_CODE, COUNTER_CODE);

  display.setTextSize(3);
  display.setCursor(8, 20);
  display.print(currentTicket);

  display.setTextSize(1);
  display.setCursor(0, 54);
  display.printf("%s %s", currentStatus.c_str(), currentPriority.c_str());
  display.display();
}

void beepShort(unsigned long durationMs = 120) {
  digitalWrite(PIN_BUZZER, HIGH);
  buzzerOffAtMs = millis() + durationMs;
}

void onMqttMessage(char* topic, byte* payload, unsigned int length) {
  if (String(topic) != topicDisplay) {
    return;
  }
  JsonDocument doc;
  if (deserializeJson(doc, payload, length) != DeserializationError::Ok) {
    return;
  }

  currentTicket   = doc["ticket_number"] | "---";
  currentStatus   = doc["status"] | "IDLE";
  currentPriority = doc["priority"] | "";
  shouldBlink     = doc["blink"] | false;

  renderOLED();
  if (shouldBlink && currentTicket != "---") {
    beepShort(150);
  }
}

void ensureWiFiConnected() {
  if (WiFi.status() == WL_CONNECTED) {
    return;
  }
  WiFi.mode(WIFI_STA);
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
  unsigned long start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 10000) {
    delay(250);
  }
  if (WiFi.status() == WL_CONNECTED) {
    configTime(7 * 3600, 0, "pool.ntp.org", "time.nist.gov");
  }
}

bool reconnectMqttNonBlocking() {
  unsigned long now = millis();
  if (now - lastReconnectAttemptMs < 3000) {
    return false;
  }
  lastReconnectAttemptMs = now;

  // Connect with LWT = OFFLINE (QoS 1, Retained)
  if (mqttClient.connect(DEVICE_UID, DEVICE_UID, DEVICE_SECRET, topicStatus.c_str(), 1, true, "OFFLINE")) {
    digitalWrite(PIN_LED_STATUS, HIGH);

    JsonDocument statusDoc;
    statusDoc["status"] = "ONLINE";
    statusDoc["fw_version"] = FW_VERSION;
    char buf[128];
    serializeJson(statusDoc, buf, sizeof(buf));
    mqttClient.publish(topicStatus.c_str(), buf, true);

    mqttClient.subscribe(topicDisplay.c_str(), 1);
    return true;
  }
  return false;
}

void publishButtonCommand(const char* action) {
  if (!mqttClient.connected()) {
    return;
  }
  eventCounter++;
  JsonDocument doc;
  doc["device_uid"] = DEVICE_UID;
  doc["event_id"]   = String(DEVICE_UID) + "-" + String(eventCounter);
  doc["action"]     = action;
  doc["ts"]         = (long)time(nullptr);

  char buf[192];
  serializeJson(doc, buf, sizeof(buf));
  mqttClient.publish(topicCommand.c_str(), buf, false);
}

void pollButtons() {
  unsigned long now = millis();
  for (int i = 0; i < 3; i++) {
    int reading = digitalRead(buttons[i].pin);
    if (reading != buttons[i].lastReading) {
      buttons[i].lastDebounceMs = now;
    }
    if ((now - buttons[i].lastDebounceMs) > DEBOUNCE_DELAY_MS) {
      if (reading != buttons[i].stableState) {
        buttons[i].stableState = reading;
        if (buttons[i].stableState == LOW) {
          beepShort(60);
          publishButtonCommand(buttons[i].action);
        }
      }
    }
    buttons[i].lastReading = reading;
  }
}

void publishHeartbeatIfDue() {
  unsigned long now = millis();
  if (!mqttClient.connected() || (now - lastHeartbeatMs < 30000)) {
    return;
  }
  lastHeartbeatMs = now;

  JsonDocument doc;
  doc["rssi"]       = WiFi.RSSI();
  doc["uptime_sec"] = (long)(now / 1000);
  doc["free_heap"]  = (long)ESP.getFreeHeap();
  doc["fw_version"] = FW_VERSION;

  char buf[192];
  serializeJson(doc, buf, sizeof(buf));
  mqttClient.publish(topicHeartbeat.c_str(), buf, false);
}

void setup() {
  Serial.begin(115200);
  Wire.begin(21, 22);

  pinMode(PIN_BTN_NEXT, INPUT_PULLUP);
  pinMode(PIN_BTN_RECALL, INPUT_PULLUP);
  pinMode(PIN_BTN_SKIP, INPUT_PULLUP);
  pinMode(PIN_BUZZER, OUTPUT);
  pinMode(PIN_LED_STATUS, OUTPUT);
  digitalWrite(PIN_BUZZER, LOW);
  digitalWrite(PIN_LED_STATUS, LOW);

  if (display.begin(SSD1306_SWITCHCAPVCC, 0x3C)) {
    renderOLED();
  }

  topicDisplay   = String("qflow/") + BRANCH_CODE + "/counter/" + COUNTER_CODE + "/display";
  topicCommand   = String("qflow/") + BRANCH_CODE + "/counter/" + COUNTER_CODE + "/command";
  topicStatus    = String("qflow/") + BRANCH_CODE + "/device/" + DEVICE_UID + "/status";
  topicHeartbeat = String("qflow/") + BRANCH_CODE + "/device/" + DEVICE_UID + "/heartbeat";

  ensureWiFiConnected();
  mqttClient.setServer(MQTT_HOST, MQTT_PORT);
  mqttClient.setCallback(onMqttMessage);
  mqttClient.setKeepAlive(30);
}

void loop() {
  unsigned long now = millis();

  if (buzzerOffAtMs > 0 && now >= buzzerOffAtMs) {
    digitalWrite(PIN_BUZZER, LOW);
    buzzerOffAtMs = 0;
  }

  if (WiFi.status() != WL_CONNECTED) {
    ensureWiFiConnected();
  }

  if (!mqttClient.connected()) {
    if (now - lastLedToggleMs > 500) {
      lastLedToggleMs = now;
      digitalWrite(PIN_LED_STATUS, !digitalRead(PIN_LED_STATUS));
    }
    reconnectMqttNonBlocking();
  } else {
    mqttClient.loop();
    pollButtons();
    publishHeartbeatIfDue();
  }
}
