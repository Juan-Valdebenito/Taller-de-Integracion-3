package main

import (
	"context"
	"strings"
	"testing"
	"time"

	microv1 "github.com/Juan-Valdebenito/Taller-de-Integracion-3/proto/gen/go/micro/v1"
)

// passBy informa a una micro en cada paradero, en orden, a los segundos indicados
// desde start.
func passBy(t *testing.T, times *GPSTimes, graph *TransitGraph, busID, routeID string, simulated bool, start time.Time, visits map[string]int, order ...string) {
	t.Helper()
	record := func(latitude, longitude float64, second int) {
		position := GPSPosition{BusID: busID, RouteID: routeID, Latitude: latitude, Longitude: longitude,
			Time: start.Add(time.Duration(second) * time.Second), Simulated: simulated}
		if !times.Record(graph, position) {
			t.Fatalf("%s at second %d was not recorded", busID, second)
		}
	}
	for visitIndex, stopID := range order {
		// Entre paraderos la micro sigue informando, lejos de todos ellos, para que no
		// parezca un corte de señal.
		if visitIndex > 0 {
			for second := visits[order[visitIndex-1]] + 60; second < visits[stopID]; second += 60 {
				record(-38.72, -72.57, second)
			}
		}
		stop := graph.Stops[stopID]
		record(stop.Latitude, stop.Longitude, visits[stopID])
	}
}

// Una 7B de ida, que pasó por Portal y Campus San Francisco, llega a Diego
// Portales en lo que falta del tramo, y al resto siguiendo su línea.
func TestArrivalsFollowTheLine(t *testing.T) {
	graph, start := loadSeedNetwork(t).buildGraph(), time.Now().Add(-10*time.Minute)
	times := NewGPSTimes()
	passBy(t, times, graph, "bus-ida", "L7B", false, start, map[string]int{"PAR-PORTAL-01": 0, "PAR-CSF-01": 240}, "PAR-PORTAL-01", "PAR-CSF-01")
	now := start.Add(300 * time.Second)
	arrivals := times.Arrivals(graph, now)
	for stopID, expected := range map[string]int{"PAR-DPORT-01": 240, "PAR-CJP-01": 1560, "PAR-MRODRI-01": 2880, "PAR-PORTAL-01": 3300, "PAR-CSF-01": 3540} {
		if got := arrivals[boardingKey{"L7B", stopID}]; len(got) != 1 || got[0] != expected {
			t.Errorf("L7B at %s = %v, want %d", stopID, got, expected)
		}
	}
}

// Una 7B de vuelta pasa por Manuel Rodríguez, a una cuadra de Diego Portales, pero
// va en el otro sentido: antes de llegar a Diego Portales da la vuelta por Portal.
func TestArrivalsRespectTheDirection(t *testing.T) {
	graph, start := loadSeedNetwork(t).buildGraph(), time.Now().Add(-30*time.Minute)
	times := NewGPSTimes()
	passBy(t, times, graph, "bus-vuelta", "L7B", false, start, map[string]int{"PAR-CJP-01": 0, "PAR-MRODRI-01": 1320}, "PAR-CJP-01", "PAR-MRODRI-01")
	arrivals := times.Arrivals(graph, start.Add(1350*time.Second))
	// Manuel Rodríguez → Portal 420, → Campus San Francisco 240, → Diego Portales 300,
	// menos los 30 s que ya avanzó.
	if got := arrivals[boardingKey{"L7B", "PAR-DPORT-01"}]; len(got) != 1 || got[0] != 930 {
		t.Fatalf("L7B at PAR-DPORT-01 = %v, want 930", got)
	}
}

// Sin dos paraderos seguidos no se sabe el sentido, y sin señal no se sabe dónde va.
func TestArrivalsNeedConfirmedRecentBuses(t *testing.T) {
	graph, start := loadSeedNetwork(t).buildGraph(), time.Now().Add(-20*time.Minute)
	times := NewGPSTimes()
	passBy(t, times, graph, "bus-sin-confirmar", "L1C", false, start, map[string]int{"PAR-CSF-01": 0}, "PAR-CSF-01")
	passBy(t, times, graph, "bus-sin-senal", "L7B", false, start, map[string]int{"PAR-PORTAL-01": 0, "PAR-CSF-01": 240}, "PAR-PORTAL-01", "PAR-CSF-01")
	if arrivals := times.Arrivals(graph, start.Add(240*time.Second+maxGPSGap+time.Second)); len(arrivals) != 0 {
		t.Fatalf("arrivals = %v, want none", arrivals)
	}
}

// Una micro simulada sirve para las llegadas, pero no enseña tiempos.
func TestSimulatedBusesOnlyGiveArrivals(t *testing.T) {
	graph, start := loadSeedNetwork(t).buildGraph(), time.Now().Add(-20*time.Minute)
	times := NewGPSTimes()
	visits := map[string]int{"PAR-PORTAL-01": 0, "PAR-CSF-01": 400, "PAR-DPORT-01": 900}
	passBy(t, times, graph, "sim-route-7B-1", "L7B", true, start, visits, "PAR-PORTAL-01", "PAR-CSF-01", "PAR-DPORT-01")
	if observed := times.Observed(graph, start.Add(900*time.Second)); len(observed.SegmentSeconds) != 0 || len(observed.HeadwaySeconds) != 0 {
		t.Fatalf("a simulated bus taught times: %+v", observed)
	}
	if arrivals := times.Arrivals(graph, start.Add(900*time.Second)); len(arrivals[boardingKey{"L7B", "PAR-CJP-01"}]) != 1 {
		t.Fatalf("arrivals = %v, want the next stop", arrivals)
	}
}

// La 7A termina en Manuel Rodríguez, pero en la calle sigue a Campus San Francisco:
// ahí empieza otra vuelta y no queda detenida en el último paradero.
func TestBusStartsAnotherLapAfterTheEndOfItsLine(t *testing.T) {
	graph, start := loadSeedNetwork(t).buildGraph(), time.Now().Add(-90*time.Minute)
	times := NewGPSTimes()
	visits := map[string]int{"PAR-CJP-02": 0, "PAR-MRODRI-01": 1980, "PAR-CSF-01": 2400, "PAR-DPORT-01": 2700}
	passBy(t, times, graph, "bus-7a", "L7A", false, start, visits, "PAR-CJP-02", "PAR-MRODRI-01", "PAR-CSF-01", "PAR-DPORT-01")
	arrivals := times.Arrivals(graph, start.Add(2700*time.Second))
	if got := arrivals[boardingKey{"L7A", "PAR-CJP-02"}]; len(got) != 1 || got[0] != 1500 {
		t.Fatalf("L7A at PAR-CJP-02 = %v, want 1500", got)
	}
}

// La espera es hasta la primera micro que pasa después de que llega el pasajero. En
// los transbordos, o sin micros conocidas, es la espera promedio.
func TestBoardingWaitUsesTheNextBus(t *testing.T) {
	weights := defaultCostWeights()
	weights.Arrivals = BusArrivals{{"L7B", "PAR-CSF-01"}: {120, 900}}
	firstBoarding, transfer := rideState{}, rideState{LastRouteID: "L1C"}
	for _, testCase := range []struct {
		state          rideState
		stopID         string
		arrivalSeconds int
		expected       int
	}{
		{firstBoarding, "PAR-CSF-01", 0, 120},
		{firstBoarding, "PAR-CSF-01", 200, 700},
		{firstBoarding, "PAR-CSF-01", 1000, 300},
		{firstBoarding, "PAR-DPORT-01", 0, 300},
		{transfer, "PAR-CSF-01", 0, 300},
	} {
		if wait := weights.boardingWaitSeconds(testCase.state, testCase.stopID, "L7B", testCase.arrivalSeconds); wait != testCase.expected {
			t.Errorf("%+v: wait %d, want %d", testCase, wait, testCase.expected)
		}
	}
}

// Si la 7B llega en 2 minutos y las demás no se sabe, se recomienda la 7B, con esa
// espera en el costo y en la explicación.
func TestRecommendationUsesTheNextBus(t *testing.T) {
	graph := loadSeedNetwork(t).buildGraph()
	request := &microv1.RecommendRoutesRequest{Origin: stopMessage("PAR-CSF-01"), Destination: stopMessage("PAR-DPORT-01"), Limit: 1}
	response, err := answerWithLiveData(graph, request, ObservedTimes{}, BusArrivals{{"L7B", "PAR-CSF-01"}: {120}})
	if err != nil {
		t.Fatal(err)
	}
	route := response.GetRoutes()[0]
	if route.GetMovements()[0].GetRouteId() != "L7B" || route.GetCost().GetWait() != 240 || !strings.Contains(route.GetExplanation(), "2 min de espera") {
		t.Fatalf("route = %v", route)
	}
}

// Las posiciones simuladas llegan por gRPC y cambian la siguiente recomendación.
func TestReportedSimulatedBusChangesTheWait(t *testing.T) {
	graph := loadSeedNetwork(t).buildGraph()
	server := gpsServer(graph)
	now := time.Now()
	position := func(stopID string, ago time.Duration) *microv1.BusPosition {
		reported := reportedAt(graph, "sim-route-7B-1", "L7B", stopID, now.Add(-ago))
		reported.Simulated = true
		return reported
	}
	for _, reported := range []*microv1.BusPosition{position("PAR-PORTAL-01", 239*time.Second), position("PAR-CSF-01", time.Second)} {
		if _, err := server.ReportPositions(context.Background(), &microv1.ReportPositionsRequest{Positions: []*microv1.BusPosition{reported}}); err != nil {
			t.Fatal(err)
		}
	}
	request := &microv1.RecommendRoutesRequest{Origin: stopMessage("PAR-CSF-01"), Destination: stopMessage("PAR-DPORT-01"), Limit: 1}
	response, err := server.RecommendRoutes(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	// La 7B acaba de pasar por Campus San Francisco: la siguiente pasada es en una
	// vuelta completa, así que se recomienda otra línea con la espera promedio.
	if route := response.GetRoutes()[0]; route.GetMovements()[0].GetRouteId() == "L7B" || route.GetCost().GetWait() != 600 {
		t.Fatalf("route = %v", route)
	}
}

// Con micros en vivo en todos los paraderos, en cada viaje de la red oficial las
// rutas siguen ordenadas por costo y su desglose suma el total.
func TestRecommendationsWithArrivalsStayConsistent(t *testing.T) {
	graph := loadSeedNetwork(t).buildGraph()
	arrivals := BusArrivals{}
	for stopID := range graph.Stops {
		for _, routeID := range []string{"L7A", "L7B", "L1C"} {
			arrivals[boardingKey{routeID, stopID}] = []int{90, 700}
		}
	}
	for originID := range graph.Stops {
		for destinationID := range graph.Stops {
			if originID == destinationID {
				continue
			}
			request := &microv1.RecommendRoutesRequest{Origin: stopMessage(originID), Destination: stopMessage(destinationID), Limit: 3}
			response, err := answerWithLiveData(graph, request, ObservedTimes{}, arrivals)
			if err != nil {
				continue
			}
			previousTotal := 0.0
			for routeIndex, route := range response.GetRoutes() {
				cost := route.GetCost()
				sum := cost.GetRide() + cost.GetWalk() + cost.GetWait() + cost.GetTransfer() + cost.GetCrowding() + cost.GetWeather()
				if routeIndex > 0 && cost.GetTotal() < previousTotal || sum-cost.GetTotal() > 1e-6 || cost.GetTotal()-sum > 1e-6 {
					t.Fatalf("%s → %s route %d: total %.1f, sum %.1f, previous %.1f", originID, destinationID, routeIndex, cost.GetTotal(), sum, previousTotal)
				}
				previousTotal = cost.GetTotal()
			}
		}
	}
}
