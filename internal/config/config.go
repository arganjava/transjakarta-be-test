package config

import (
    "log"
    "os"
    "strconv"
)

// Runtime configuration loaded dari env var.
type Config struct {
    AppPort             string
    DatabaseURL         string
    MQTTBrokerURL       string
    MQTTClientID        string
    RabbitURL           string
    GeofenceCenterLat   float64
    GeofenceCenterLon   float64
    GeofenceRadiusMeter float64
}

func getenv(key, def string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return def
}

func getfloat(key string, def float64) float64 {
    if v := os.Getenv(key); v != "" {
        f, err := strconv.ParseFloat(v, 64)
        if err == nil {
            return f
        }
        log.Printf("config: invalid float for %s: %v, using default %v", key, v, def)
    }
    return def
}

// Load loads config from env var
func Load() Config {
    return Config{
        AppPort:             getenv("APP_PORT", "8080"),
        DatabaseURL:         getenv("DATABASE_URL", "postgres://postgres:postgres@postgres:5432/fleet?sslmode=disable"),
        MQTTBrokerURL:       getenv("MQTT_BROKER_URL", "tcp://mosquitto:1883"),
        MQTTClientID:        getenv("MQTT_CLIENT_ID", "fleet-subscriber"),
        RabbitURL:           getenv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
        GeofenceCenterLat:   getfloat("GEOFENCE_CENTER_LAT", -6.175392),
        GeofenceCenterLon:   getfloat("GEOFENCE_CENTER_LON", 106.827153),
        GeofenceRadiusMeter: getfloat("GEOFENCE_RADIUS_METERS", 50),
    }
}
