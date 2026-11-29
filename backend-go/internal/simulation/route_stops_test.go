package simulation

import "testing"

// Cada línea entrega sus paraderos en orden, sin repetir el inicio del circuito.
func TestRouteStopsFollowTheRoute(t *testing.T) {
	expected := map[string][]string{
		"route-7A": {"PAR-CSF-01", "PAR-DPORT-01", "PAR-CJP-02", "PAR-MRODRI-01"},
		"route-7B": {"PAR-PORTAL-01", "PAR-CSF-01", "PAR-DPORT-01", "PAR-CJP-01", "PAR-MRODRI-01"},
		"route-1C": {"PAR-PORTAL-01", "PAR-CSF-01", "PAR-DPORT-01", "PAR-BARROS-01", "PAR-MRODRI-01"},
	}
	for routeID, stopIDs := range expected {
		stops, simulated := RouteStops(routeID)
		if !simulated || len(stops) != len(stopIDs) {
			t.Fatalf("%s: %d stops, simulated %v; want %d", routeID, len(stops), simulated, len(stopIDs))
		}
		for index, stop := range stops {
			if stop.ID != stopIDs[index] || stop.Order != index+1 || stop.RouteID != routeID || stop.Name == "" || stop.Latitude == 0 {
				t.Errorf("%s stop %d = %+v, want %s", routeID, index, stop, stopIDs[index])
			}
		}
	}
	if stops, simulated := RouteStops("ruta-de-la-base"); simulated || stops != nil {
		t.Fatalf("an unknown route returned %v", stops)
	}
}
