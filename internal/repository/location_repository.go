package repository

import (
    "context"

    "github.com/transjakarta/fleet-management/internal/models"
    "gorm.io/gorm"
)

// LocationRepository provides access to vehicle_loctions table using GORM.
type LocationRepository struct {
    db *gorm.DB
}

func NewLocationRepository(db *gorm.DB) *LocationRepository {
    return &LocationRepository{db: db}
}

// Migrate creates/updates the vehicle_loctions table.
func (r *LocationRepository) Migrate(ctx context.Context) error {
    // Backward compatibility: rename old table if present
    raw := `DO $$
	BEGIN
		IF to_regclass('public.vehicle_loctions') IS NULL AND to_regclass('public.vehicle_locations') IS NOT NULL THEN
			EXECUTE 'ALTER TABLE public.vehicle_locations RENAME TO vehicle_loctions';
		END IF;
	END $$;`
    if err := r.db.WithContext(ctx).Exec(raw).Error; err != nil {
        return err
    }
    return r.db.WithContext(ctx).AutoMigrate(&models.VehicleLocation{})
}

func (r *LocationRepository) Insert(ctx context.Context, loc models.VehicleLocation) error {
    return r.db.WithContext(ctx).Create(&loc).Error
}

func (r *LocationRepository) GetLatest(ctx context.Context, vehicleID string) (models.VehicleLocation, error) {
    var loc models.VehicleLocation
    err := r.db.WithContext(ctx).
        Where("vehicle_id = ?", vehicleID).
        Order("timestamp DESC").
        First(&loc).Error
    return loc, err
}

func (r *LocationRepository) GetHistory(ctx context.Context, vehicleID string, start, end int64) ([]models.VehicleLocation, error) {
    q := r.db.WithContext(ctx).Where("vehicle_id = ?", vehicleID)
    if start > 0 {
        q = q.Where("timestamp >= ?", start)
    }
    if end > 0 {
        q = q.Where("timestamp <= ?", end)
    }
    var res []models.VehicleLocation
    if err := q.Order("timestamp ASC").Find(&res).Error; err != nil {
        return nil, err
    }
    return res, nil
}
