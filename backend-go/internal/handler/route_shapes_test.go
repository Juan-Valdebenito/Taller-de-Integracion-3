package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// Cada línea entrega sus tramos por las calles, con IDs de micro_service, y cada
// tramo empieza donde terminó el anterior.
func TestRouteShapes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/shapes", RouteShapes)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/shapes", nil))

	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") == "" {
		t.Fatalf("status = %d, cache = %q", recorder.Code, recorder.Header().Get("Cache-Control"))
	}
	var shapes routeShapesJSON
	if err := json.Unmarshal(recorder.Body.Bytes(), &shapes); err != nil {
		t.Fatal(err)
	}
	for _, lineID := range []string{"L7A", "L7B", "L1C"} {
		legs := shapes.Lines[lineID]
		if len(legs) < 4 {
			t.Fatalf("%s has %d legs", lineID, len(legs))
		}
		for legIndex, leg := range legs {
			if leg.FromStopID == "" || leg.ToStopID == "" || len(leg.Path) < 2 {
				t.Fatalf("%s leg %d = %+v", lineID, legIndex, leg)
			}
			if legIndex > 0 {
				previous := legs[legIndex-1]
				if previous.ToStopID != leg.FromStopID || math.Abs(previous.Path[len(previous.Path)-1][0]-leg.Path[0][0]) > 1e-9 {
					t.Fatalf("%s leg %d does not continue the previous one", lineID, legIndex)
				}
			}
		}
	}
	// El tramo de la 7B entre Campus San Francisco y Diego Portales, que usan las
	// rutas recomendadas.
	found := false
	for _, leg := range shapes.Lines["L7B"] {
		found = found || (leg.FromStopID == "PAR-CSF-01" && leg.ToStopID == "PAR-DPORT-01")
	}
	if !found {
		t.Fatal("L7B has no leg from PAR-CSF-01 to PAR-DPORT-01")
	}
}
