package simulation

import "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/domain"

// RouteStops entrega los paraderos de una línea simulada en el orden en que la
// recorre la micro. Así el mapa puede mostrar su próxima parada aunque la línea no
// esté en la base. Responde false si routeID no es una línea simulada.
func RouteStops(routeID string) ([]domain.Stop, bool) {
	for _, route := range Routes {
		if route.ID != routeID {
			continue
		}
		nodes := make(map[string]RouteNode, len(route.Nodes))
		for _, node := range route.Nodes {
			nodes[node.ID] = node
		}
		stops := make([]domain.Stop, 0, len(route.Segments)+1)
		added := make(map[string]bool)
		addStop := func(stopID string) {
			node, known := nodes[stopID]
			// Los circuitos terminan donde empiezan: cada paradero va una sola vez.
			if !known || added[stopID] {
				return
			}
			added[stopID] = true
			stops = append(stops, domain.Stop{
				ID: node.ID, Name: node.Name, Latitude: node.Position.Lat, Longitude: node.Position.Lng,
				Order: len(stops) + 1, RouteID: route.ID,
			})
		}
		for _, segment := range route.Segments {
			addStop(segment.FromStopID)
			addStop(segment.ToStopID)
		}
		return stops, true
	}
	return nil, false
}

// StreetLegs entrega el camino por las calles de cada tramo de una línea simulada,
// entre dos paraderos seguidos. Sirve para dibujar las rutas recomendadas sin
// cruzar edificios. Responde nil si routeID no es una línea simulada.
func StreetLegs(routeID string) []RouteLeg {
	legs, simulated := temucoRouteLegs[routeID]
	if !simulated {
		return nil
	}
	return append([]RouteLeg(nil), legs...)
}
