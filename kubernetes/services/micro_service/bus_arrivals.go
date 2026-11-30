package main

// Cuándo llega la próxima micro de cada línea a cada paradero, según dónde va cada
// micro. Reemplaza la espera supuesta en la primera subida del pasajero.

import (
	"sort"
	"time"
)

// boardingKey es un paradero de una línea, donde el pasajero espera la micro.
type boardingKey struct{ RouteID, StopID string }

// BusArrivals son los segundos que faltan para que pase cada micro por cada
// paradero de su línea, de menor a mayor. Vacío si no se sabe dónde van las micros.
type BusArrivals map[boardingKey][]int

// Arrivals calcula las llegadas con las micros que van confirmadas en su línea. El
// sentido lo da el último paradero de la línea por el que pasó cada una, no la calle
// en que va: una micro de vuelta por la misma calle tiene que dar la vuelta antes de
// llegar a un paradero de ida. graph debe tener los tiempos corregidos con el GPS.
func (times *GPSTimes) Arrivals(graph *TransitGraph, now time.Time) BusArrivals {
	arrivals := make(BusArrivals)
	times.mutex.Lock()
	defer times.mutex.Unlock()
	for _, progress := range times.buses {
		if !progress.isConfirmed || now.Sub(progress.lastSeenAt) > maxGPSGap {
			continue
		}
		// Desde el último paradero se suman los tramos de su línea, y se descuenta lo
		// que ya avanzó.
		secondsAhead := -int(now.Sub(progress.arrivedAt).Seconds())
		stopID := progress.lastStopID
		for range graph.Stops {
			edge, found := lineEdgeFrom(graph, progress.routeID, stopID)
			if !found {
				break
			}
			secondsAhead += edge.BaseTimeSec
			stopID = edge.ToStopID
			key := boardingKey{progress.routeID, stopID}
			arrivals[key] = append(arrivals[key], max(0, secondsAhead))
			if stopID == progress.lastStopID {
				break
			}
		}
	}
	for key := range arrivals {
		sort.Ints(arrivals[key])
	}
	return arrivals
}

// lineEdgeFrom es el tramo de la línea que sale de un paradero.
func lineEdgeFrom(graph *TransitGraph, routeID, stopID string) (Edge, bool) {
	for _, edge := range graph.Edges[stopID] {
		if edge.RouteID == routeID {
			return edge, true
		}
	}
	return Edge{}, false
}

// waitFrom es cuánto espera el pasajero que llega al paradero en arrivalSeconds: hasta
// la primera micro que pasa después. Las que pasan antes ya no le sirven. Responde
// false si no se conoce ninguna.
func (arrivals BusArrivals) waitFrom(routeID, stopID string, arrivalSeconds int) (int, bool) {
	for _, busSeconds := range arrivals[boardingKey{routeID, stopID}] {
		if busSeconds >= arrivalSeconds {
			return busSeconds - arrivalSeconds, true
		}
	}
	return 0, false
}

// walkArrivalSeconds es cuándo llega el pasajero a pie a cada paradero, desde que sale.
// startSeconds es lo que ya caminó para llegar al primer paradero. Hay pocas
// caminatas entre paraderos, así que basta con revisar de nuevo cada paradero
// mejorado.
func walkArrivalSeconds(graph *TransitGraph, from string, startSeconds int) map[string]int {
	arrival := map[string]int{from: startSeconds}
	pending := []string{from}
	for len(pending) > 0 {
		stopID := pending[0]
		pending = pending[1:]
		for _, edge := range graph.Edges[stopID] {
			if edge.RouteID != walkRouteID {
				continue
			}
			seconds := arrival[stopID] + edge.BaseTimeSec
			if known, seen := arrival[edge.ToStopID]; !seen || seconds < known {
				arrival[edge.ToStopID] = seconds
				pending = append(pending, edge.ToStopID)
			}
		}
	}
	return arrival
}
