package geofence

import "math"

func DistanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
    const R = 6371000.0 // meters
    dLat := (lat2 - lat1) * math.Pi / 180
    dLon := (lon2 - lon1) * math.Pi / 180
    la1 := lat1 * math.Pi / 180
    la2 := lat2 * math.Pi / 180
    a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Sin(dLon/2)*math.Sin(dLon/2)*math.Cos(la1)*math.Cos(la2)
    c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
    return R * c
}

func Inside(lat, lon, centerLat, centerLon, radiusMeters float64) bool {
    return DistanceMeters(lat, lon, centerLat, centerLon) <= radiusMeters
}
