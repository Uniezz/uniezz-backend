package meetups

import "math"

const (
	minOffsetMeters = 150
	maxOffsetMeters = 300
	metersPerDegree = 111320
)

// publicPoint moves the real place 150–300 m in a direction picked by two
// random numbers in [0, 1), so the map never shows where students meet to
// anyone outside the meetup.
func publicPoint(latitude, longitude, distanceRand, bearingRand float64) (float64, float64) {
	distance := minOffsetMeters + distanceRand*(maxOffsetMeters-minOffsetMeters)
	bearing := bearingRand * 2 * math.Pi
	lat := latitude + distance*math.Cos(bearing)/metersPerDegree
	lng := longitude + distance*math.Sin(bearing)/(metersPerDegree*math.Cos(latitude*math.Pi/180))
	lat = math.Max(-90, math.Min(90, lat))
	if lng > 180 {
		lng -= 360
	} else if lng < -180 {
		lng += 360
	}
	return lat, lng
}
