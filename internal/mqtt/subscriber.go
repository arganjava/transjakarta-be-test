package mqtt

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "log"
    "strings"
    "sync"
    "time"

    paho "github.com/eclipse/paho.mqtt.golang"
    "github.com/transjakarta/fleet-management/internal/config"
    "github.com/transjakarta/fleet-management/internal/geofence"
    "github.com/transjakarta/fleet-management/internal/models"
    "github.com/transjakarta/fleet-management/internal/rabbitmq"
    "github.com/transjakarta/fleet-management/internal/repository"
)

// Publisher defines a method to publish a single location message to MQTT.
type Publisher interface {
    PublishLocation(ctx context.Context, loc models.VehicleLocation) error
}

// Subscriber handles MQTT subscription, validation, persistence, and geofence events.
type Subscriber struct {
    cfg     config.Config
    repo    *repository.LocationRepository
    rabbit  *rabbitmq.Client
    client  paho.Client
    started bool
    mu      sync.Mutex
    inside  sync.Map // vehicleID -> bool (inside geofence)
}

func NewSubscriber(cfg config.Config, repo *repository.LocationRepository, rabbit *rabbitmq.Client) *Subscriber {
    return &Subscriber{cfg: cfg, repo: repo, rabbit: rabbit}
}

func (s *Subscriber) Start(ctx context.Context) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    if s.started {
        return nil
    }
    opts := paho.NewClientOptions().AddBroker(s.cfg.MQTTBrokerURL).SetClientID(s.cfg.MQTTClientID)
    opts.SetAutoReconnect(true)
    opts.SetConnectRetry(true)
    opts.SetConnectRetryInterval(2 * time.Second)
    opts.SetOnConnectHandler(func(c paho.Client) {
        // Subscribe to wildcard topic once connected
        if token := c.Subscribe("/fleet/vehicle/+/location", 1, s.handleMessage); token.Wait() && token.Error() != nil {
            log.Printf("mqtt subscribe error: %v", token.Error())
        } else {
            log.Printf("mqtt subscribed to /fleet/vehicle/+/location")
        }
    })
    client := paho.NewClient(opts)
    if token := client.Connect(); token.Wait() && token.Error() != nil {
        return token.Error()
    }
    s.client = client
    s.started = true
    go func() {
        <-ctx.Done()
        client.Disconnect(250)
    }()
    return nil
}

// PublishLocation publishes a single location payload to the MQTT topic for the vehicle.
func (s *Subscriber) PublishLocation(ctx context.Context, loc models.VehicleLocation) error {
    if err := validateLocation(loc); err != nil {
        return err
    }
    s.mu.Lock()
    client := s.client
    s.mu.Unlock()
    if client == nil || !client.IsConnected() {
        return fmt.Errorf("mqtt client not connected")
    }
    payload, err := json.Marshal(loc)
    if err != nil {
        return err
    }
    topic := fmt.Sprintf("/fleet/vehicle/%s/location", loc.VehicleID)
    t := client.Publish(topic, 1, false, payload)
    if ok := t.WaitTimeout(3 * time.Second); !ok {
        return fmt.Errorf("publish timeout")
    }
    return t.Error()
}

func (s *Subscriber) handleMessage(_ paho.Client, msg paho.Message) {
    // Topic: /fleet/vehicle/{vehicle_id}/location
    topic := msg.Topic()
    parts := strings.Split(topic, "/")
    if len(parts) < 5 {
        log.Printf("mqtt: invalid topic %s", topic)
        return
    }
    vehicleID := parts[3]
    var loc models.VehicleLocation
    if err := json.Unmarshal(msg.Payload(), &loc); err != nil {
        log.Printf("mqtt: invalid json: %v", err)
        return
    }
    // Validate minimal fields
    if loc.VehicleID == "" {
        loc.VehicleID = vehicleID
    }
    if err := validateLocation(loc); err != nil {
        log.Printf("mqtt: invalid payload: %v", err)
        return
    }
    ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
    defer cancel()
    if err := s.repo.Insert(ctx, loc); err != nil {
        log.Printf("db insert error: %v", err)
        return
    }
    // Geofence check with entry detection
    curInside := geofence.Inside(loc.Latitude, loc.Longitude, s.cfg.GeofenceCenterLat, s.cfg.GeofenceCenterLon, s.cfg.GeofenceRadiusMeter)
    var prevInside bool
    if v, ok := s.inside.Load(loc.VehicleID); ok {
        prevInside, _ = v.(bool)
    }
    s.inside.Store(loc.VehicleID, curInside)
    if curInside && !prevInside {
        if s.rabbit != nil {
            evt := map[string]any{
                "vehicle_id": loc.VehicleID,
                "event":      "geofence_entry",
                "location": map[string]any{
                    "latitude":  loc.Latitude,
                    "longitude": loc.Longitude,
                },
                "timestamp": loc.Timestamp,
            }
            ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
            defer cancel()
            if err := s.rabbit.PublishJSON(ctx, evt); err != nil {
                log.Printf("rabbit publish error: %v", err)
            }
        }
    }
}

func validateLocation(loc models.VehicleLocation) error {
    if loc.VehicleID == "" {
        return errors.New("vehicle_id required")
    }
    if loc.Latitude < -90 || loc.Latitude > 90 {
        return errors.New("invalid latitude")
    }
    if loc.Longitude < -180 || loc.Longitude > 180 {
        return errors.New("invalid longitude")
    }
    if loc.Timestamp <= 0 {
        return errors.New("invalid timestamp")
    }
    return nil
}
