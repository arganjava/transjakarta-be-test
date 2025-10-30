package main

import (
    "context"
    "log"
    "os"
    "os/signal"
    "syscall"

    "github.com/transjakarta/fleet-management/internal/config"
    "github.com/transjakarta/fleet-management/internal/rabbitmq"
)

func main() {
    cfg := config.Load()
    rmq, err := rabbitmq.New(cfg.RabbitURL, "fleet.events", "geofence_alerts")
    if err != nil {
        log.Fatalf("rabbitmq connect: %v", err)
    }
    defer rmq.Close()

    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()
    go func() {
        if err := rmq.LogConsume(ctx, "geofence-worker"); err != nil {
            log.Printf("worker stopped: %v", err)
        }
    }()

    sig := make(chan os.Signal, 1)
    signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
    <-sig
    cancel()
}
