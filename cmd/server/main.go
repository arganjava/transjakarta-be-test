package main

import (
    "context"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "github.com/transjakarta/fleet-management/internal/config"
    "github.com/transjakarta/fleet-management/internal/db"
    "github.com/transjakarta/fleet-management/internal/httpapi"
    "github.com/transjakarta/fleet-management/internal/mqtt"
    "github.com/transjakarta/fleet-management/internal/rabbitmq"
    "github.com/transjakarta/fleet-management/internal/repository"
)

func main() {
    cfg := config.Load()

    gdb, err := db.Connect(cfg.DatabaseURL)
    if err != nil {
        log.Fatalf("db connect: %v", err)
    }
    sqlDB, err := gdb.DB()
    if err != nil {
        log.Fatalf("db sql handle: %v", err)
    }
    defer sqlDB.Close()

    repo := repository.NewLocationRepository(gdb)
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    if err := repo.Migrate(ctx); err != nil {
        log.Fatalf("db migrate: %v", err)
    }
    cancel()

    // RabbitMQ client untuk geofence publisher
    rmq, err := rabbitmq.New(cfg.RabbitURL, "fleet.events", "geofence_alerts")
    if err != nil {
        log.Printf("rabbitmq connect error (continuing without geofence): %v", err)
    }
    defer func() {
        if rmq != nil {
            rmq.Close()
        }
    }()

    // MQTT subscriber
    sub := mqtt.NewSubscriber(cfg, repo, rmq)
    ctxSub, cancelSub := context.WithCancel(context.Background())
    if err := sub.Start(ctxSub); err != nil {
        log.Fatalf("mqtt start: %v", err)
    }
    defer cancelSub()

    // HTTP API (pass MQTT publisher, RabbitMQ client, and config)
    srv := httpapi.New(repo, sub, rmq, cfg)
    httpSrv := &http.Server{Addr: ":" + cfg.AppPort, Handler: srv.Handler()}
    go func() {
        log.Printf("http server listening on :%s", cfg.AppPort)
        if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("http: %v", err)
        }
    }()

    // Graceful shutdown
    sig := make(chan os.Signal, 1)
    signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
    <-sig
    log.Printf("shutting down")
    ctxShutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancelShutdown()
    _ = httpSrv.Shutdown(ctxShutdown)
}
