package spiral

import "math"

const EarthKmPerDegLat = 111.32

type State struct {
	RKm    float64
	Theta  float64
	StepKm float64
}

type Point struct {
	Lat float64
	Lng float64
}

type Policy struct {
	StepMin float64
	StepMax float64
	RMax    float64
	Cap     int
}

func Clamp(n, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, n))
}

// StepKmFromResult matches the old Worker: step follows NEW pins, not the wire cap.
// Saturated (~cap new) slows down; zero new jumps to StepMax.
func StepKmFromResult(newCount, cap int, stepMin, stepMax float64) float64 {
	if cap <= 0 {
		cap = 100
	}
	if newCount >= cap {
		return Clamp(16, stepMin, math.Min(22, stepMax))
	}
	if newCount <= 0 {
		return stepMax
	}
	switch {
	case newCount < 5:
		return Clamp(95, stepMin, stepMax)
	case newCount < 15:
		return Clamp(70, stepMin, stepMax)
	case newCount < 40:
		return Clamp(48, stepMin, stepMax)
	case newCount < 70:
		return Clamp(34, stepMin, stepMax)
	case newCount < 90:
		return Clamp(24, stepMin, stepMax)
	default:
		return Clamp(16, stepMin, stepMax)
	}
}

func MergeStep(prev, observed float64, saturated bool, stepMin, stepMax float64) float64 {
	if saturated {
		return Clamp(math.Min(prev, observed), stepMin, stepMax)
	}
	return Clamp(prev*0.35+observed*0.65, stepMin, stepMax)
}

// Advance one Archimedean step from Germany-style origin.
// Returns the sample point and the cursor AFTER that point (same contract as the old TS walker).
func Advance(state State, origin Point, pol Policy) (Point, State, bool) {
	step := Clamp(state.StepKm, pol.StepMin, pol.StepMax)
	if state.RKm <= 0 {
		return origin, State{RKm: step, Theta: 0, StepKm: step}, true
	}
	if state.RKm > pol.RMax {
		return Point{}, state, false
	}
	north := state.RKm * math.Cos(state.Theta)
	east := state.RKm * math.Sin(state.Theta)
	point := offset(origin.Lat, origin.Lng, north, east)
	arc := step / math.Max(state.RKm, step)
	nextTheta := state.Theta + arc
	nextR := state.RKm
	if nextTheta >= math.Pi*2 {
		nextTheta -= math.Pi * 2
		nextR += step
	}
	return point, State{RKm: nextR, Theta: nextTheta, StepKm: step}, true
}

func offset(lat, lng, northKm, eastKm float64) Point {
	dLat := northKm / EarthKmPerDegLat
	cos := math.Cos(lat * math.Pi / 180)
	dLng := eastKm / (EarthKmPerDegLat * math.Max(0.2, cos))
	outLng := lng + dLng
	for outLng > 180 {
		outLng -= 360
	}
	for outLng < -180 {
		outLng += 360
	}
	return Point{
		Lat: math.Round((lat+dLat)*1e5) / 1e5,
		Lng: math.Round(outLng*1e5) / 1e5,
	}
}
