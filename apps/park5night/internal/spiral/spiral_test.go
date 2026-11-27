package spiral

import "testing"

func TestAdvanceDoesNotResetRadius(t *testing.T) {
	pol := Policy{StepMin: 10, StepMax: 130, RMax: 22000, Cap: 100}
	origin := Point{Lat: 51, Lng: 10}
	_, next, ok := Advance(State{RKm: 400, Theta: 1.2, StepKm: 28}, origin, pol)
	if !ok {
		t.Fatal("expected a point")
	}
	if next.RKm < 400 {
		t.Fatalf("cursor rewound: %+v", next)
	}
}

func TestZeroNewJumpsStep(t *testing.T) {
	got := StepKmFromResult(0, 100, 10, 130)
	if got != 130 {
		t.Fatalf("got %v", got)
	}
}

func TestSaturatedSlows(t *testing.T) {
	got := StepKmFromResult(100, 100, 10, 130)
	if got > 22 {
		t.Fatalf("saturated step %v", got)
	}
}
