package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/simulation"
)

// routeShapeLegJSON es el camino por las calles entre dos paraderos seguidos, con
// los mismos IDs de paradero que los movimientos de las rutas recomendadas.
type routeShapeLegJSON struct {
	FromStopID string       `json:"from_stop_id"`
	ToStopID   string       `json:"to_stop_id"`
	Path       [][2]float64 `json:"path"`
}

// routeShapesJSON agrupa los tramos por línea de micro_service, por ejemplo "L7B",
// que es el route_id de los movimientos en micro.
type routeShapesJSON struct {
	Lines map[string][]routeShapeLegJSON `json:"lines"`
}

func newRouteShapesJSON() routeShapesJSON {
	shapes := routeShapesJSON{Lines: make(map[string][]routeShapeLegJSON)}
	for _, route := range simulation.Routes {
		lineID, known := microLineID(route.ID)
		if !known {
			continue
		}
		for _, leg := range simulation.StreetLegs(route.ID) {
			path := make([][2]float64, 0, len(leg.Path))
			for _, point := range leg.Path {
				path = append(path, [2]float64{point.Lat, point.Lng})
			}
			shapes.Lines[lineID] = append(shapes.Lines[lineID], routeShapeLegJSON{FromStopID: leg.FromStopID, ToStopID: leg.ToStopID, Path: path})
		}
	}
	return shapes
}

// RouteShapes godoc
// GET /api/v1/mapinfo/micro/route-shapes — público, como los paraderos del mapa.
// El recorrido no cambia mientras el servidor corre, así que el navegador puede
// guardarlo una hora.
func RouteShapes(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.JSON(http.StatusOK, newRouteShapesJSON())
}
