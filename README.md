# Backend Manajemen Armada Transjakarta (Go)

Mengimplementasikan persyaratan: pelanggan MQTT, penyimpanan PostgreSQL, REST API, event geofence RabbitMQ, layanan Dockerized, dan penerbit MQTT tiruan.

## Arsitektur
Lihat docs/architecture.md untuk diagram sistem, aliran data, dan topologi deployment.

## Fitur
- Pelanggan MQTT mendengarkan di /fleet/vehicle/{vehicle_id}/location (JSON divalidasi)
- Tabel PostgreSQL `vehicle_loctions` menyimpan lokasi dan migrasi sederhana saat startup
- REST API (Gin):
    - GET /vehicles/{vehicle_id}/location (terbaru)
    - GET /vehicles/{vehicle_id}/history?start=UNIX&end=UNIX
- Event Geofence saat berada dalam radius 50m (dapat dikonfigurasi) diterbitkan ke RabbitMQ exchange `fleet.events`, queue `geofence_alerts`
- Layanan worker mengonsumsi dan mencatat `geofence_alerts`
- Penerbit tiruan mengirim pesan MQTT setiap 2 detik (mendukung beberapa ID kendaraan)
- Docker Compose menjalankan semuanya

## Mulai cepat (Docker Compose)
Prasyarat: Docker, Docker Compose.

1) Salin contoh env jika diperlukan

```bash
cp .env.example .env
```

2) build dan jalankan

```bash
docker compose up --build
```

Service:
- API: http://localhost:8080
- Postgres: localhost:5432 (fleet/postgres/postgres)
- RabbitMQ UI: http://localhost:15672 (guest/guest)
- Mosquitto (MQTT): tcp://localhost:1883

3) Data
- API location: GET http://localhost:8080/vehicles/B1234XYZ/location
- API history: GET http://localhost:8080/vehicles/B1234XYZ/history?start=...&end=...
- RabbitMQ UI -> Queues -> geofence_alerts (pesan yang dicatat oleh worker)

Publisher service diaktifkan secara default dan menerbitkan untuk ID kendaraan: B1234XYZ, B4321ABC setiap 2 detik.

## Pengembangan lokal (tanpa Docker)
Run infrastruktur dengan Docker, lalu jalankan proses Go secara lokal.

```bash
# hanya infra
docker compose up postgres rabbitmq mosquitto -d

# server
APP_PORT=8080 \
DATABASE_URL=postgres://postgres:postgres@localhost:5432/fleet?sslmode=disable \
MQTT_BROKER_URL=tcp://localhost:1883 \
RABBITMQ_URL=amqp://guest:guest@localhost:5672/ \
go run ./cmd/server

# worker
RABBITMQ_URL=amqp://guest:guest@localhost:5672/ \
go run ./cmd/worker

# publisher
MQTT_BROKER_URL=tcp://localhost:1883 \
VEHICLE_IDS=B1234XYZ,B4321ABC \
go run ./cmd/publisher
```

## Env variables
Lihat .env.example untuk semua variabel. Yang utama:
- DATABASE_URL (DSN wadah default)
- MQTT_BROKER_URL (default tcp://mosquitto:1883)
- RABBITMQ_URL (default amqp://guest:guest@rabbitmq:5672/)
- GEOFENCE_CENTER_LAT/LON, GEOFENCE_RADIUS_METERS
- VEHICLE_IDS untuk mock publisher

## Model data
Tabel: `vehicle_loctions`
- vehicle_id TEXT
- latitude DOUBLE PRECISION
- longitude DOUBLE PRECISION
- timestamp BIGINT (detik UNIX)

## Postman
Import docs/postman_collection.json dan atur base_url = http://localhost:8080.

## Catatan pengujian
- Migrasi berjalan saat server startup.
- Pelanggan MQTT memvalidasi skema JSON dan rentang numerik.
- Geofence menggunakan Haversine; pusat default adalah Monas (-6.175392, 106.827153) dan radius 50m.
- Worker mencatat `geofence_alerts` yang masuk.

## Struktur project
- cmd/server: API + consumer MQTT + migrasi db
- cmd/worker: consumer RabbitMQ
- cmd/publisher: publisher mock MQTT
- internal/*: config, db, repository, httpapi, mqtt, geofence, rabbitmq
- configs/mosquitto.conf: konfigurasi broker MQTT