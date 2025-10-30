package db

import (
    "context"
    "time"

    "gorm.io/driver/postgres"
    "gorm.io/gorm"
    "gorm.io/gorm/logger"
)

func Connect(dsn string) (*gorm.DB, error) {
    gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
        PrepareStmt: true,
        Logger:      logger.Default.LogMode(logger.Warn),
    })
    if err != nil {
        return nil, err
    }
    // Tune the underlying connection pool
    sqldb, err := gdb.DB()
    if err != nil {
        return nil, err
    }
    sqldb.SetMaxOpenConns(20)
    sqldb.SetMaxIdleConns(10)
    sqldb.SetConnMaxLifetime(30 * time.Minute)

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    if err := sqldb.PingContext(ctx); err != nil {
        _ = sqldb.Close()
        return nil, err
    }
    return gdb, nil
}
