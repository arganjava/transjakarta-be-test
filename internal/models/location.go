package models

import "time"

// VehicleLocation represents a location record for a vehicle.
// GORM model with explicit table/column mapping and composite index on (vehicle_id, timestamp).
type VehicleLocation struct {
    ID        uint      `json:"-" gorm:"primaryKey;autoIncrement"`
    VehicleID string    `json:"vehicle_id" gorm:"column:vehicle_id;index:idx_vehicle_time,priority:1;not null"`
    Latitude  float64   `json:"latitude" gorm:"column:latitude;not null"`
    Longitude float64   `json:"longitude" gorm:"column:longitude;not null"`
    Timestamp int64     `json:"timestamp" gorm:"column:timestamp;index:idx_vehicle_time,priority:2;not null"`
    CreatedAt time.Time `json:"-" gorm:"column:created_at;autoCreateTime"`
}

func (VehicleLocation) TableName() string { return "vehicle_loctions" }
