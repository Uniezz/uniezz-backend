package meetups

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestPublicPoint(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 1000 {
		lat, lng := publicPoint(51.2465, 22.5684, r.Float64(), r.Float64())
		dy := (lat - 51.2465) * metersPerDegree
		dx := (lng - 22.5684) * metersPerDegree * math.Cos(51.2465*math.Pi/180)
		if d := math.Hypot(dx, dy); d < minOffsetMeters-1 || d > maxOffsetMeters+1 {
			t.Fatalf("the public point is %.0f m from the place, want 150–300 m", d)
		}
	}
}
