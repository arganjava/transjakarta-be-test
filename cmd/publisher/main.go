package main

import (
    "encoding/json"
    "flag"
    "fmt"
    "log"
    "math"
    "math/rand"
    "os"
    "strconv"
    "strings"
    "time"

    paho "github.com/eclipse/paho.mqtt.golang"
)

func main() {
    broker := getenv("MQTT_BROKER_URL", "tcp://mosquitto:1883")
    clientID := getenv("MQTT_PUB_CLIENT_ID", "fleet-publisher")
    vehiclesEnv := getenv("VEHICLE_IDS", "B1234XYZ")
    vehicles := strings.Split(vehiclesEnv, ",")

    centerLat := getfloat("PUB_CENTER_LAT", -6.175392)
    centerLon := getfloat("PUB_CENTER_LON", 106.827153)
    radiusM := getfloat("PUB_RADIUS_M", 150.0)

    flag.Parse()

    opts := paho.NewClientOptions().AddBroker(broker).SetClientID(clientID)
    opts.SetAutoReconnect(true)
    client := paho.NewClient(opts)
    if t := client.Connect(); t.Wait() && t.Error() != nil {
        log.Fatalf("mqtt connect: %v", t.Error())
    }
    defer client.Disconnect(250)

    rand.Seed(time.Now().UnixNano())
    log.Printf("publishing mock locations for %v to %s", vehicles, broker)
    for {
        for _, vid := range vehicles {
            lat, lon := jitterAround(centerLat, centerLon, radiusM)
            payload := map[string]any{
                "vehicle_id": vid,
                "latitude":   lat,
                "longitude":  lon,
                "timestamp":  time.Now().Unix(),
            }
            b, _ := json.Marshal(payload)
            topic := fmt.Sprintf("/fleet/vehicle/%s/location", vid)
            if token := client.Publish(topic, 1, false, b); token.Wait() && token.Error() != nil {
                log.Printf("publish error: %v", token.Error())
            }
        }
        time.Sleep(2 * time.Second)
    }
}

func jitterAround(lat, lon, radiusMeters float64) (float64, float64) {
    // random point (lat,lon)
    r := radiusMeters * math.Sqrt(rand.Float64())
    theta := rand.Float64() * 2 * math.Pi
    metersPerDegLat := 111320.0
    metersPerDegLon := 111320.0 * math.Cos(lat*math.Pi/180)
    return lat + (r*math.Sin(theta))/metersPerDegLat, lon + (r*math.Cos(theta))/metersPerDegLon
}

func getenv(k, d string) string {
    if v := os.Getenv(k); v != "" {
        return v
    }
    return d
}
func getfloat(k string, d float64) float64 {
    if v := os.Getenv(k); v != "" {
        if f, err := strconv.ParseFloat(v, 64); err == nil {
            return f
        }
    }
    return d
}
