package simulation

import (
	"math"
	"testing"
	"time"

	ws "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/websocket"
)

// weekdayAt arma una hora del miércoles 2 de diciembre de 2026.
func weekdayAt(hour, minute int) time.Time {
	return time.Date(2026, 12, 2, hour, minute, 0, 0, chileLocation())
}

func TestTravelTimeFactorIsSlowerAtPeakThanAtNight(t *testing.T) {
	morningPeak := TravelTimeFactor(weekdayAt(8, 0))
	eveningPeak := TravelTimeFactor(weekdayAt(18, 0))
	night := TravelTimeFactor(weekdayAt(3, 0))

	if morningPeak <= 1 || eveningPeak <= 1 {
		t.Fatalf("en hora punta los tramos deben tardar más que el tiempo base: mañana %.2f, tarde %.2f", morningPeak, eveningPeak)
	}
	if night >= 1 {
		t.Fatalf("de noche los tramos deben tardar menos que el tiempo base, obtuve %.2f", night)
	}
}

func TestTravelTimeFactorChangesGraduallyWithinTheHour(t *testing.T) {
	atSeven := TravelTimeFactor(weekdayAt(7, 0))
	atSevenThirty := TravelTimeFactor(weekdayAt(7, 30))
	atEight := TravelTimeFactor(weekdayAt(8, 0))

	wantHalfway := (atSeven + atEight) / 2
	if math.Abs(atSevenThirty-wantHalfway) > 1e-9 {
		t.Fatalf("a las 7:30 el factor debe quedar a medio camino: esperaba %.3f, obtuve %.3f", wantHalfway, atSevenThirty)
	}
}

func TestTravelTimeFactorWrapsFromMidnightToNextDay(t *testing.T) {
	lateNight := TravelTimeFactor(weekdayAt(23, 59))
	if math.Abs(lateNight-weekdayTravelTimeFactors[0]) > 0.01 {
		t.Fatalf("a las 23:59 el factor debe acercarse al de las 00 h (%.2f), obtuve %.3f", weekdayTravelTimeFactors[0], lateNight)
	}
}

func TestWeekendPeaksAreLighterThanWeekdayPeaks(t *testing.T) {
	saturdayMorning := time.Date(2026, 12, 5, 8, 0, 0, 0, chileLocation())
	weekdayFactor := TravelTimeFactor(weekdayAt(8, 0))
	saturdayFactor := TravelTimeFactor(saturdayMorning)

	if saturdayFactor >= weekdayFactor || saturdayFactor <= 1 {
		t.Fatalf("el sábado la punta debe ser menor que en día hábil pero mayor que el tiempo base: hábil %.2f, sábado %.2f", weekdayFactor, saturdayFactor)
	}
	if nightFactor := TravelTimeFactor(saturdayMorning.Add(-5 * time.Hour)); nightFactor != weekdayTravelTimeFactors[3] {
		t.Fatalf("la noche del fin de semana no cambia: esperaba %.2f, obtuve %.2f", weekdayTravelTimeFactors[3], nightFactor)
	}
}

func TestTrafficLevelAt(t *testing.T) {
	testCases := []struct {
		moment    time.Time
		wantLevel TrafficLevel
	}{
		{weekdayAt(3, 0), TrafficFree},
		{weekdayAt(10, 30), TrafficFree},
		{weekdayAt(12, 30), TrafficModerate},
		{weekdayAt(8, 0), TrafficCongested},
		{weekdayAt(18, 0), TrafficCongested},
	}
	for _, testCase := range testCases {
		if gotLevel := TrafficLevelAt(testCase.moment); gotLevel != testCase.wantLevel {
			t.Errorf("a las %s esperaba tráfico %s, obtuve %s", testCase.moment.Format("15:04"), testCase.wantLevel, gotLevel)
		}
	}
}

// speedAt hace andar una micro de prueba a una hora fija y devuelve la
// velocidad que informa en movimiento y la latitud a la que llega.
func speedAt(t *testing.T, startTime string) (speedKmh, reachedLatitude float64) {
	t.Helper()
	route := &RouteDefinition{
		ID:                   "traffic-route",
		Capacity:             20,
		Waypoints:            []Waypoint{{Lat: 0, Lng: 0}, {Lat: 0.01, Lng: 0}},
		SegmentTravelSeconds: []int{100, 100},
	}
	// El reloj real no avanza: la hora simulada queda fija en startTime.
	fixedRealTime := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clock, err := newSimulationClockAt(startTime, 1, func() time.Time { return fixedRealTime })
	if err != nil {
		t.Fatal(err)
	}
	simulator := NewBusSimulator("traffic-bus", route, 0, nil, 10*time.Second)
	simulator.clock = clock
	var lastUpdate ws.BusLocationData
	simulator.publish = func(data ws.BusLocationData) { lastUpdate = data }

	for range 5 {
		simulator.tick()
	}
	return lastUpdate.Speed, lastUpdate.Latitude
}

func TestBusIsSlowerAtPeakHourThanAtNight(t *testing.T) {
	peakSpeed, peakLatitude := speedAt(t, "08:00")
	nightSpeed, nightLatitude := speedAt(t, "03:00")

	if peakSpeed >= nightSpeed {
		t.Fatalf("en hora punta la micro debe ir más lenta: punta %.1f km/h, noche %.1f km/h", peakSpeed, nightSpeed)
	}
	if peakLatitude >= nightLatitude {
		t.Fatalf("en el mismo tiempo la micro debe avanzar menos en hora punta: punta %.5f, noche %.5f", peakLatitude, nightLatitude)
	}
	// Con el tiempo base del tramo (100 s para ~1,1 km) iría a unos 40 km/h;
	// el factor de las 8:00 (1,45) la deja en unos 27,6 km/h.
	wantPeakSpeed := haversineMeters(0, 0, 0.01, 0) / (100 * weekdayTravelTimeFactors[8]) * 3.6
	if math.Abs(peakSpeed-wantPeakSpeed) > 0.1 {
		t.Fatalf("velocidad en punta: esperaba %.1f km/h, obtuve %.1f km/h", wantPeakSpeed, peakSpeed)
	}
}
