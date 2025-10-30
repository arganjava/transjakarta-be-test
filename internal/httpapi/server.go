package httpapi

import (
    "context"
    "errors"
    "log"
    "math"
    "net/http"
    "strconv"
    "time"

    "github.com/gin-contrib/cors"
    "github.com/gin-gonic/gin"
    "github.com/transjakarta/fleet-management/internal/config"
    "github.com/transjakarta/fleet-management/internal/models"
    "github.com/transjakarta/fleet-management/internal/mqtt"
    "github.com/transjakarta/fleet-management/internal/rabbitmq"
    "github.com/transjakarta/fleet-management/internal/repository"
    "gorm.io/gorm"
)

// Server wraps Gin and repositories.
type Server struct {
    r    *gin.Engine
    repo *repository.LocationRepository
    pub  mqtt.Publisher
    rmq  *rabbitmq.Client
    cfg  config.Config
}

func New(repo *repository.LocationRepository, pub mqtt.Publisher, rmq *rabbitmq.Client, cfg config.Config) *Server {
    r := gin.New()
    r.Use(gin.Logger(), gin.Recovery(), cors.Default())
    s := &Server{r: r, repo: repo, pub: pub, rmq: rmq, cfg: cfg}
    s.routes()
    return s
}

func (s *Server) routes() {
    s.r.GET("/vehicles/:id/location", s.getLatest)
    s.r.GET("/vehicles/:id/history", s.getHistory)
    // Single-message publisher simulation
    s.r.POST("/simulator/mqtt", s.simulateMqtt)
    // RabbitMQ geofence event simulation
    s.r.POST("/simulator/rabbitmq", s.simulateRabbit)
}

func (s *Server) Handler() http.Handler { return s.r }

func (s *Server) getLatest(c *gin.Context) {
    id := c.Param("id")
    loc, err := s.repo.GetLatest(c.Request.Context(), id)
    if err != nil {
        if errors.Is(err, gorm.ErrRecordNotFound) {
            c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
            return
        }
        log.Printf("getLatest error: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal"})
        return
    }
    c.JSON(http.StatusOK, loc)
}

func (s *Server) getHistory(c *gin.Context) {
    id := c.Param("id")
    var start, end int64
    if v := c.Query("start"); v != "" {
        if x, err := strconv.ParseInt(v, 10, 64); err == nil {
            start = x
        }
    }
    if v := c.Query("end"); v != "" {
        if x, err := strconv.ParseInt(v, 10, 64); err == nil {
            end = x
        }
    }
    items, err := s.repo.GetHistory(c.Request.Context(), id, start, end)
    if err != nil {
        log.Printf("getHistory error: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal"})
        return
    }
    c.JSON(http.StatusOK, items)
}

// simulatePublish publishes a single MQTT message for a vehicle with optional overrides.
func (s *Server) simulateMqtt(c *gin.Context) {
    if s.pub == nil {
        c.JSON(http.StatusServiceUnavailable, gin.H{"error": "publisher unavailable"})
        return
    }
    // Request body with optional fields
    type reqBody struct {
        VehicleID string   `json:"vehicle_id" binding:"required"`
        Latitude  *float64 `json:"latitude"`
        Longitude *float64 `json:"longitude"`
        Timestamp *int64   `json:"timestamp"`
    }
    var body reqBody
    if err := c.ShouldBindJSON(&body); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
        return
    }
    lat := s.cfg.GeofenceCenterLat
    lon := s.cfg.GeofenceCenterLon
    if body.Latitude != nil {
        lat = *body.Latitude
    }
    if body.Longitude != nil {
        lon = *body.Longitude
    }
    // Optional jitter radius via query param (meters)
    radiusM := 0.0
    if v := c.Query("radius_m"); v != "" {
        if f, err := strconv.ParseFloat(v, 64); err == nil {
            radiusM = f
        }
    }
    if radiusM > 0 && (body.Latitude == nil || body.Longitude == nil) {
        lat, lon = jitterAround(lat, lon, radiusM)
    }
    ts := time.Now().Unix()
    if body.Timestamp != nil && *body.Timestamp > 0 {
        ts = *body.Timestamp
    }
    loc := models.VehicleLocation{
        VehicleID: body.VehicleID,
        Latitude:  lat,
        Longitude: lon,
        Timestamp: ts,
    }
    if err := s.pub.PublishLocation(c.Request.Context(), loc); err != nil {
        c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
        return
    }
    c.JSON(http.StatusAccepted, gin.H{"status": "published", "topic": "/fleet/vehicle/" + body.VehicleID + "/location", "payload": loc})
}

// jitterAround returns a random point within radiusMeters of the center.
func jitterAround(lat, lon, radiusMeters float64) (float64, float64) {
    if radiusMeters <= 0 {
        return lat, lon
    }
    // random point in circle of radiusMeters around (lat,lon)
    r := radiusMeters * math.Sqrt(randFloat64())
    theta := 2 * math.Pi * randFloat64()
    metersPerDegLat := 111320.0
    metersPerDegLon := 111320.0 * math.Cos(lat*math.Pi/180)
    return lat + (r*math.Sin(theta))/metersPerDegLat, lon + (r*math.Cos(theta))/metersPerDegLon
}

// randFloat64 is a minimal LCG-based RNG to avoid adding new deps here; seed by time.
var rngState uint64 = uint64(time.Now().UnixNano())

func randFloat64() float64 {
    // xorshift64*
    x := rngState
    x ^= x >> 12
    x ^= x << 25
    x ^= x >> 27
    rngState = x
    return float64((x*2685821657736338717)>>(64-53)) / (1 << 53)
}

// simulateRabbit publishes a single geofence_entry event to RabbitMQ.
func (s *Server) simulateRabbit(c *gin.Context) {
    if s.rmq == nil {
        c.JSON(http.StatusServiceUnavailable, gin.H{"error": "rabbitmq unavailable"})
        return
    }
    type reqBody struct {
        VehicleID string   `json:"vehicle_id" binding:"required"`
        Latitude  *float64 `json:"latitude"`
        Longitude *float64 `json:"longitude"`
        Timestamp *int64   `json:"timestamp"`
        Event     string   `json:"event"` // default geofence_entry
    }
    var body reqBody
    if err := c.ShouldBindJSON(&body); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
        return
    }
    lat := s.cfg.GeofenceCenterLat
    lon := s.cfg.GeofenceCenterLon
    if body.Latitude != nil {
        lat = *body.Latitude
    }
    if body.Longitude != nil {
        lon = *body.Longitude
    }
    ts := time.Now().Unix()
    if body.Timestamp != nil && *body.Timestamp > 0 {
        ts = *body.Timestamp
    }
    evtType := body.Event
    if evtType == "" {
        evtType = "geofence_entry"
    }
    evt := map[string]any{
        "vehicle_id": body.VehicleID,
        "event":      evtType,
        "location": map[string]any{
            "latitude":  lat,
            "longitude": lon,
        },
        "timestamp": ts,
    }
    ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
    defer cancel()
    if err := s.rmq.PublishJSON(ctx, evt); err != nil {
        c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
        return
    }
    c.JSON(http.StatusAccepted, gin.H{"status": "published", "exchange": "fleet.events", "queue": "geofence_alerts", "payload": evt})
}
