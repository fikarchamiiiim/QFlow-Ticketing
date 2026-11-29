# QFlow ESP32 Counter Node (PlatformIO Blueprint)

Firmware cetak biru untuk unit loket fisik QFlow berbasis **ESP32 DevKit V1** yang terhubung ke broker **Eclipse Mosquitto** melalui protokol MQTT.

## Daftar Komponen
- 1x **ESP32 DevKit V1**
- 1x **OLED 0.96" I2C (SSD1306, alamat `0x3C`)**
- 3x **Tactile Push Button** (`CALL_NEXT`, `RECALL`, `SKIP`)
- 1x **Active Buzzer 3.3V**
- Kabel jumper & breadboard

## Tabel Wiring Pinout

| Komponen | Pin Komponen | Pin ESP32 | Catatan |
| :--- | :--- | :--- | :--- |
| OLED SSD1306 | `VCC` / `GND` | `3V3` / `GND` | Daya 3.3V |
| OLED SSD1306 | `SDA` / `SCL` | `GPIO 21` / `GPIO 22` | Bus I2C default ESP32 |
| Tombol `CALL_NEXT` | 1 kaki ke GPIO, 1 ke GND | `GPIO 12` | `INPUT_PULLUP`, debounce 50ms |
| Tombol `RECALL` | 1 kaki ke GPIO, 1 ke GND | `GPIO 13` | `INPUT_PULLUP`, debounce 50ms |
| Tombol `SKIP` | 1 kaki ke GPIO, 1 ke GND | `GPIO 14` | `INPUT_PULLUP`, debounce 50ms |
| Active Buzzer | `+` / `-` | `GPIO 27` / `GND` | Bunyi singkat saat panggilan baru |
| LED Status MQTT | Built-in | `GPIO 2` | Berkedip saat reconnect, stabil saat terhubung |

## Topik MQTT yang Digunakan
- **Subscribe (QoS 1, Retained):** `qflow/{branchCode}/counter/{counterCode}/display`
- **Publish Command (QoS 1):** `qflow/{branchCode}/counter/{counterCode}/command`
- **Publish Status & LWT (QoS 1, Retained):** `qflow/{branchCode}/device/{deviceUid}/status`
- **Publish Heartbeat (QoS 0, tiap 30s):** `qflow/{branchCode}/device/{deviceUid}/heartbeat`

## Build & Flash (PlatformIO CLI)
```bash
cd iot/esp32-counter-node
# Sesuaikan WIFI_SSID, WIFI_PASSWORD, MQTT_HOST, BRANCH_CODE, COUNTER_CODE, DEVICE_UID, DEVICE_SECRET di src/main.cpp
pio run
pio run -t upload
pio device monitor
```
