package tracker

import "math"

// toGCJ02 applies the coordinate offset used by the mini program's map.
// Storage retains the device's original WGS84 coordinates.
func toGCJ02(lat, lng float64) (float64, float64) {
	if lng < 72.004 || lng > 137.8347 || lat < 0.8293 || lat > 55.8271 {
		return lat, lng
	}
	const (
		semiMajorAxis = 6378245.0
		eccentricity  = 0.006693421622965943
	)
	x, y := lng-105, lat-35
	common := (20*math.Sin(6*x*math.Pi) + 20*math.Sin(2*x*math.Pi)) * 2 / 3
	latOffset := -100 + 2*x + 3*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x))
	latOffset += common + (20*math.Sin(y*math.Pi)+40*math.Sin(y*math.Pi/3))*2/3
	latOffset += (160*math.Sin(y*math.Pi/12) + 320*math.Sin(y*math.Pi/30)) * 2 / 3
	lngOffset := 300 + x + 2*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x))
	lngOffset += common + (20*math.Sin(x*math.Pi)+40*math.Sin(x*math.Pi/3))*2/3
	lngOffset += (150*math.Sin(x*math.Pi/12) + 300*math.Sin(x*math.Pi/30)) * 2 / 3
	latRad := lat * math.Pi / 180
	sinLat := math.Sin(latRad)
	correction := 1 - eccentricity*sinLat*sinLat
	latDelta := latOffset * 180 * correction * math.Sqrt(correction) / (semiMajorAxis * (1 - eccentricity) * math.Pi)
	lngDelta := lngOffset * 180 * math.Sqrt(correction) / (semiMajorAxis * math.Cos(latRad) * math.Pi)
	return lat + latDelta, lng + lngDelta
}
