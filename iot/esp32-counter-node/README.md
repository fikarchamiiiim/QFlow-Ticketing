# QFlow ESP32 Counter Node (PlatformIO Blueprint)

Blueprint firmware for a physical QFlow counter unit based on **ESP32 DevKit V1** connected to an **Eclipse Mosquitto** broker via the MQTT protocol.

## Bill of Materials
- 1x **ESP32 DevKit V1**
- 1x **0.96" I2C OLED (SSD1306, address `0x3C`)**
- 3x **Tactile Push Buttons** (`CALL_NEXT`, `RECALL`, `SKIP`)
- 1x **3.3V Active Buzzer**
- Jumper wires & breadboard

## Pinout Wiring Table

| Component | Component Pin | ESP32 Pin | Notes |
| :--- | :--- | :--- | :--- |
| OLED SSD1306 | `VCC` / `GND` | `3V3` / `GND` | 3.3V power |
| OLED SSD1306 | `SDA` / `SCL` | `GPIO 21` / `GPIO 22` | Default ESP32 I2C bus |
| `CALL_NEXT` Button | 1 leg to GPIO, 1 to GND | `GPIO 12` | `INPUT_PULLUP`, 50ms debounce |
| `RECALL` Button | 1 leg to GPIO, 1 to GND | `GPIO 13` | `INPUT_PULLUP`, 50ms debounce |
| `SKIP` Button | 1 leg to GPIO, 1 to GND | `GPIO 14` | `INPUT_PULLUP`, 50ms debounce |
| Active Buzzer | `+` / `-` | `GPIO 27` / `GND` | Short beep on new call |
| MQTT Status LED | Built-in | `GPIO 2` | Blinks while reconnecting, solid when connected |

## MQTT Topics Used
- **Subscribe (QoS 1, Retained):** `qflow/{branchCode}/counter/{counterCode}/display`
- **Publish Command (QoS 1):** `qflow/{branchCode}/counter/{counterCode}/command`
- **Publish Status & LWT (QoS 1, Retained):** `qflow/{branchCode}/device/{deviceUid}/status`
- **Publish Heartbeat (QoS 0, every 30s):** `qflow/{branchCode}/device/{deviceUid}/heartbeat`

## Build & Flash (PlatformIO CLI)
```bash
cd iot/esp32-counter-node
# Configure WIFI_SSID, WIFI_PASSWORD, MQTT_HOST, BRANCH_CODE, COUNTER_CODE, DEVICE_UID, DEVICE_SECRET in src/main.cpp
pio run
pio run -t upload
pio device monitor
```
