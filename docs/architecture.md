# System Architecture - Transjakarta Fleet Management (Go)

This document describes the architecture, data flow, and deployment topology of the system implemented in this repository.

Overview
- Goal: Ingest vehicle locations via MQTT, store them in PostgreSQL, expose REST APIs for latest/history, and publish geofence-entry events to RabbitMQ for downstream processing.
- Runtime: Docker Compose orchestrates all services for local/dev run.

Components
- API + Subscriber (Go, cmd/server)
  - Gin HTTP API: latest and history endpoints.
  - MQTT subscriber: listens to /fleet/vehicle/{vehicle_id}/location, validates JSON, persists to DB, checks geofence and publishes events to RabbitMQ.
  - Repository/DB: PostgreSQL access via GORM.
  - Geofence: Haversine radius check (50m, configurable).
  - RabbitMQ client: publish "geofence_entry" events (fanout exchange).
- Worker (Go, cmd/worker)
  - Consumes geofence_alerts queue and logs events (example downstream processor).
- Publisher (Go, cmd/publisher)
  - Sends mock location JSON every 2s to help test the pipeline.
- Infrastructure
  - Eclipse Mosquitto (MQTT broker)
  - PostgreSQL (location storage)
  - RabbitMQ (event bus)

High-level diagram
```mermaid
flowchart LR
    subgraph Clients
      A["REST Client (Postman, curl)"]
    end

    subgraph Infra
      M[("Mosquitto MQTT broker")]
      P[(PostgreSQL)]
      R[(RabbitMQ)]
    end

    subgraph Services
      S["Go Server (API + MQTT Subscriber)"]
      W["Go Worker (Rabbit consumer)"]
      Pub["Go Publisher (Mock MQTT)"]
    end

    A -->|HTTP| S
    Pub -->|"/fleet/vehicle/{id}/location JSON every 2s"| M
    M -->|subscribe| S
    S -->|INSERT| P
    S -->|"publish geofence_entry"| R
    R -->|consume| W
```

Sequence (ingest + geofence)
```mermaid
sequenceDiagram
    participant Pub as Publisher
    participant M as Mosquitto
    participant S as Server (Subscriber)
    participant DB as PostgreSQL
    participant RMQ as RabbitMQ
    participant W as Worker

    Pub->>M: Publish JSON to /fleet/vehicle/{id}/location
    S-->>M: Subscribe /fleet/vehicle/+/location
    M-->>S: Deliver message
    S->>S: Validate JSON + bounds
    S->>DB: INSERT vehicle_loctions
    S->>S: Geofence(Haversine, 50m)
    alt first entry or entry transition
      S->>RMQ: Publish { event: geofence_entry, ... }
      RMQ-->>W: Deliver event
      W->>W: Process/log event
    end
```

Data model
- Table: vehicle_loctions
  - vehicle_id TEXT
  - latitude DOUBLE PRECISION
  - longitude DOUBLE PRECISION
  - timestamp BIGINT (UNIX seconds)
  - created_at TIMESTAMPTZ (managed by app)
- Index: (vehicle_id, timestamp)

Messaging contract
- MQTT topic: /fleet/vehicle/{vehicle_id}/location (QoS1)
- Payload JSON:
  - vehicle_id: string
  - latitude: float [-90, 90]
  - longitude: float [-180, 180]
  - timestamp: int64 > 0 (unix seconds)
- Geofence rule (configurable): circle center (lat, lon), radius meters (default 50m)
- RabbitMQ:
  - Exchange: fleet.events (fanout, durable)
  - Queue: geofence_alerts (durable), bound to exchange
  - Event JSON:
    {
      "vehicle_id": "B1234XYZ",
      "event": "geofence_entry",
      "location": { "latitude": -6.20, "longitude": 106.84 },
      "timestamp": 1715003456
    }

Configuration
- APP_PORT (default 8080)
- DATABASE_URL (PostgreSQL DSN)
- MQTT_BROKER_URL (e.g., tcp://mosquitto:1883)
- MQTT_CLIENT_ID
- RABBITMQ_URL (e.g., amqp://guest:guest@rabbitmq:5672/)
- GEOFENCE_CENTER_LAT/LON (default Monas: -6.175392, 106.827153)
- GEOFENCE_RADIUS_METERS (default 50)
- Publisher:
  - MQTT_PUB_CLIENT_ID, VEHICLE_IDS, PUB_CENTER_LAT/LON, PUB_RADIUS_M

Resiliency & concerns
- MQTT client uses auto-reconnect and connect retry.
- DB connections pooled via GORM’s underlying *sql.DB.
- RabbitMQ channel/connection created once; publishing includes timestamps and persistent delivery mode.
- Geofence entry uses in-memory map per vehicle to avoid spamming events; resets with process restarts.

Ports & endpoints
- API: GET /healthz
- API: GET /vehicles/{id}/location
- API: GET /vehicles/{id}/history?start=&end=
- Broker ports:
  - MQTT: 1883
  - PostgreSQL: 5432
  - RabbitMQ: 5672 (AMQP), 15672 (management UI)

Deployment (Docker Compose)
- Services: backend (server), worker, publisher, postgres, rabbitmq, mosquitto.
- Health checks ensure infra readiness before backend start.
- For local development, you can run only infra via compose and execute Go binaries locally.

Trade-offs and future work
- OpenAPI/Swagger spec can be added for API discoverability.
- Persist geofence state across restarts if needed (e.g., Redis).
- Rate-limit or deduplicate events when vehicles hover near boundary.
- Add indexes/partitioning for large-scale history queries.
- Add auth/tenanting if required.
