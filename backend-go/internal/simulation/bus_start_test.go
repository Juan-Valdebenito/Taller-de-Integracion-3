package simulation

import (
	"math"
	"testing"
	"time"
)

// Micros creadas en el mismo instante deben tener semillas distintas; antes
// todas partían con la misma cantidad de pasajeros.
func TestBusRandomSeedDiffersBetweenBusesCreatedAtTheSameTime(t *testing.T) {
	sameInstant := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	seenSeeds := map[int64]string{}
	for _, route := range Routes {
		for busNumber := 1; busNumber <= route.BusCount; busNumber++ {
			busID := route.ID + "-" + string(rune('0'+busNumber))
			seed := busRandomSeed(busID, sameInstant)
			if otherBusID, repeated := seenSeeds[seed]; repeated {
				t.Fatalf("%s y %s tienen la misma semilla", busID, otherBusID)
			}
			seenSeeds[seed] = busID
		}
	}
}

func TestBusesCreatedTogetherStartWithDifferentPassengers(t *testing.T) {
	route := &RouteDefinition{ID: "seed-route", Capacity: 40, Waypoints: []Waypoint{{Lat: 0, Lng: 0}, {Lat: 0, Lng: 1}}}
	distinctPassengerCounts := map[int]bool{}
	for busNumber := 1; busNumber <= 9; busNumber++ {
		simulator := NewBusSimulator("sim-seed-route-"+string(rune('0'+busNumber)), route, 0, nil, time.Second)
		distinctPassengerCounts[simulator.passengers] = true
	}
	// Con 20 valores posibles, que 9 micros repitan todas el mismo es casi imposible.
	if len(distinctPassengerCounts) < 3 {
		t.Fatalf("9 micros creadas juntas partieron con solo %d cantidades distintas de pasajeros", len(distinctPassengerCounts))
	}
}

// La 7B y la 1C parten en Portal Temuco: con el corrimiento por línea, su
// primera micro ya no sale en el mismo punto y al mismo tiempo.
func TestLineOffsetSeparatesLinesSharingTheFirstStop(t *testing.T) {
	for _, route := range Routes {
		withoutOffsetPoint, withoutOffsetSeconds := route.startPosition(0, 0)
		withOffsetPoint, withOffsetSeconds := route.startPosition(0, 0.5)
		if withoutOffsetPoint != 0 || withoutOffsetSeconds != 0 {
			t.Fatalf("%s: sin corrimiento la primera micro debe partir al inicio", route.ID)
		}
		if withOffsetPoint == 0 && withOffsetSeconds == 0 {
			t.Fatalf("%s: con corrimiento la primera micro no debe partir al inicio", route.ID)
		}
	}
}

// El corrimiento mueve a todas las micros de la línea por igual: siguen
// separadas por un tercio de la vuelta.
func TestLineOffsetKeepsBusesEvenlySpaced(t *testing.T) {
	const lineOffset = 1.0 / 3
	for _, route := range Routes {
		lapSeconds := 0.0
		startSeconds := make([]float64, len(route.waypointSeconds))
		for pointIndex, seconds := range route.waypointSeconds {
			startSeconds[pointIndex] = lapSeconds
			lapSeconds += seconds
		}
		for busIndex := range route.BusCount {
			wantSeconds := lapSeconds * (float64(busIndex) + lineOffset) / float64(route.BusCount)
			pointIndex, secondsIntoSegment := route.startPosition(busIndex, lineOffset)
			if gotSeconds := startSeconds[pointIndex] + secondsIntoSegment; math.Abs(gotSeconds-wantSeconds) > 0.001 {
				t.Errorf("%s micro %d parte a los %.0f s de la vuelta, esperaba %.0f s", route.ID, busIndex+1, gotSeconds, wantSeconds)
			}
		}
	}
}
