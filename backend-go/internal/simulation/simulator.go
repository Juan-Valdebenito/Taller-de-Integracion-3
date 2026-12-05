package simulation

import (
	"context"
	"hash/fnv"
	"math"
	"math/rand"
	"time"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/domain/service"
	ws "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/websocket"
)

// BusSimulator mueve un bus virtual a lo largo de los waypoints de su ruta
// en ciclo infinito, publicando actualizaciones al Hub WebSocket.
type BusSimulator struct {
	busID           string
	routeDef        *RouteDefinition
	index           int // índice del waypoint actual
	segmentElapsed  float64
	passengers      int // pasajeros actuales
	hub             *ws.Hub
	tickDur         time.Duration
	speedMultiplier float64
	rng             *rand.Rand
	publish         func(ws.BusLocationData)
	passengerFlow   *service.PassengerFlowService
	lastFlow        service.PassengerFlowResult
	// dwellRemaining es cuánto le falta a la micro detenida en un paradero.
	dwellRemaining float64
	// Pasajeros que todavía deben bajar y subir en el paradero actual. Se reparten
	// en la detención, para que no cambien todos de golpe.
	pendingAlightings, pendingBoardings int
	// clock es la hora simulada que define el tráfico. Sin reloj, los tramos
	// tardan su tiempo base.
	clock *SimulationClock
}

const (
	defaultTickDuration = 2 * time.Second
	// stopDwellSeconds es cuánto se detiene la micro en cada paradero mientras
	// suben y bajan pasajeros. Es un supuesto: los datos oficiales no lo incluyen.
	stopDwellSeconds = 20.0
)

// NewBusSimulator crea un simulador para un bus individual.
// startIndex permite escalonar los buses en distintas posiciones iniciales
// de la ruta para que no salgan todos del mismo punto.
func NewBusSimulator(busID string, route *RouteDefinition, startIndex int, hub *ws.Hub, tickDur time.Duration) *BusSimulator {
	rng := rand.New(rand.NewSource(busRandomSeed(busID, time.Now())))

	// Pasajeros iniciales aleatorios entre 8 y 28.
	initialPassengers := 8 + rng.Intn(20)
	if tickDur <= 0 {
		tickDur = defaultTickDuration
	}

	return &BusSimulator{
		busID:           busID,
		routeDef:        route,
		index:           startIndex % len(route.Waypoints),
		passengers:      initialPassengers,
		hub:             hub,
		tickDur:         tickDur,
		speedMultiplier: 1,
		rng:             rng,
		publish:         hub.PublishInternal,
	}
}

// busRandomSeed da a cada micro su propia secuencia de azar. Antes la semilla era
// la hora más el largo del ID; como todas se crean en el mismo instante y sus
// IDs miden lo mismo, todas sacaban los mismos números. Ahora se mezcla un hash
// del ID, distinto para cada micro aunque se creen a la vez.
func busRandomSeed(busID string, createdAt time.Time) int64 {
	idHash := fnv.New64a()
	_, _ = idHash.Write([]byte(busID))
	return createdAt.UnixNano() ^ int64(idHash.Sum64())
}

// Run ejecuta el loop de simulación. Debe llamarse como goroutine.
// Se detiene cuando ctx es cancelado.
func (s *BusSimulator) Run(ctx context.Context) {
	ticker := time.NewTicker(s.tickDur)
	defer ticker.Stop()

	// Emitir posición inicial de inmediato (sin esperar el primer tick)
	s.tick()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

// tick publica la posición interpolada y avanza el bus según el tiempo del tick.
// Detenida en un paradero, la micro informa velocidad 0 en el paradero.
func (s *BusSimulator) tick() {
	wps := s.routeDef.Waypoints
	n := len(wps)

	if s.dwellRemaining > 0 {
		s.movePassengersAtStop()
		stop, next := wps[s.index], wps[(s.index+1)%n]
		s.publish(s.locationData(stop.Lat, stop.Lng, calcHeading(stop.Lat, stop.Lng, next.Lat, next.Lng), 0))
		s.dwellRemaining -= s.tickDur.Seconds() * s.speedMultiplier
		return
	}

	curr := wps[s.index]
	next := wps[(s.index+1)%n]
	segmentDuration := s.trafficAdjustedDurationSeconds(s.index)
	progress := math.Min(1, s.segmentElapsed/segmentDuration)
	latitude := curr.Lat + (next.Lat-curr.Lat)*progress
	longitude := curr.Lng + (next.Lng-curr.Lng)*progress

	// Calcular heading real entre waypoints
	heading := calcHeading(curr.Lat, curr.Lng, next.Lat, next.Lng)

	// La velocidad se deriva del tramo, como en route_stops.distance_meters /
	// base_travel_time_seconds del esquema de nodos.
	speed := haversineMeters(curr.Lat, curr.Lng, next.Lat, next.Lng) / segmentDuration * 3.6

	// Los pasajeros no cambian en movimiento: suben y bajan al llegar a un paradero.
	s.publish(s.locationData(latitude, longitude, heading, speed))

	// Avanzar por el tramo; un tick largo puede atravesar más de un nodo.
	s.segmentElapsed += s.tickDur.Seconds() * s.speedMultiplier
	for s.segmentElapsed >= segmentDuration {
		s.segmentElapsed -= segmentDuration
		s.index = (s.index + 1) % n
		if s.passengerFlow != nil && s.routeDef.isStop(s.index) {
			s.lastFlow = s.passengerFlow.ProcessStop(service.PassengerFlowInput{
				BusID:             s.busID,
				RouteID:           s.routeDef.ID,
				StopIndex:         s.index,
				CurrentPassengers: s.passengers,
				Capacity:          s.routeDef.Capacity,
			})
			s.passengers = s.lastFlow.CurrentPassengers
		}
		// Solo las líneas con paraderos definidos se detienen; en las demás todos
		// los puntos cuentan como paradero. Al detenerse, los pasajeros bajan y
		// suben de a poco durante la detención.
		if s.routeDef.stopWaypoints != nil && s.routeDef.isStop(s.index) {
			if s.passengerFlow != nil {
				s.passengers += s.lastFlow.Alightings - s.lastFlow.Boardings
				s.pendingAlightings, s.pendingBoardings = s.lastFlow.Alightings, s.lastFlow.Boardings
			}
			s.dwellRemaining, s.segmentElapsed = stopDwellSeconds, 0
			return
		}
		segmentDuration = s.trafficAdjustedDurationSeconds(s.index)
	}
}

// trafficAdjustedDurationSeconds es lo que tarda el tramo con el tráfico de la
// hora simulada: el tiempo base por el factor de esa hora. Así, en hora punta
// la micro avanza más lento y la velocidad que informa baja.
func (s *BusSimulator) trafficAdjustedDurationSeconds(index int) float64 {
	baseDuration := s.segmentDurationSeconds(index)
	if s.clock == nil {
		return baseDuration
	}
	return baseDuration * TravelTimeFactor(s.clock.Now())
}

// movePassengersAtStop baja y sube una parte de los pasajeros pendientes: primero
// bajan y después suben, repartidos en los ticks que quedan de la detención. En el
// último tick termina con todos.
func (s *BusSimulator) movePassengersAtStop() {
	ticksLeft := int(math.Ceil(s.dwellRemaining / (s.tickDur.Seconds() * s.speedMultiplier)))
	pending := s.pendingAlightings + s.pendingBoardings
	if pending == 0 || ticksLeft < 1 {
		return
	}
	people := (pending + ticksLeft - 1) / ticksLeft
	alighting := min(people, s.pendingAlightings)
	boarding := min(people-alighting, s.pendingBoardings)
	s.passengers += boarding - alighting
	s.pendingAlightings -= alighting
	s.pendingBoardings -= boarding
}

// locationData es lo que se publica de la micro en una posición.
func (s *BusSimulator) locationData(latitude, longitude, heading, speed float64) ws.BusLocationData {
	return ws.BusLocationData{
		BusID:             s.busID,
		RouteID:           s.routeDef.ID,
		Latitude:          latitude,
		Longitude:         longitude,
		Heading:           heading,
		Speed:             math.Round(speed*10) / 10,
		CurrentPassengers: s.passengers,
		Capacity:          s.routeDef.Capacity,
		Boardings:         s.lastFlow.Boardings,
		Alightings:        s.lastFlow.Alightings,
		StudentBoardings:  s.lastFlow.StudentBoardings,
		RejectedBoardings: s.lastFlow.RejectedBoardings,
		TotalBoardings:    s.lastFlow.TotalBoardings,
		TotalAlightings:   s.lastFlow.TotalAlightings,
		TotalStudents:     s.lastFlow.TotalStudents,
	}
}

// ── Funciones auxiliares ──────────────────────────────────────────────────────

// calcHeading calcula el heading (ángulo 0–360°) entre dos puntos GPS.
// 0 = Norte, 90 = Este, 180 = Sur, 270 = Oeste.
func calcHeading(lat1, lng1, lat2, lng2 float64) float64 {
	lat1R := lat1 * math.Pi / 180
	lat2R := lat2 * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180

	x := math.Sin(dLng) * math.Cos(lat2R)
	y := math.Cos(lat1R)*math.Sin(lat2R) - math.Sin(lat1R)*math.Cos(lat2R)*math.Cos(dLng)

	heading := math.Atan2(x, y) * 180 / math.Pi
	// Normalizar a [0, 360)
	return math.Mod(heading+360, 360)
}

func (s *BusSimulator) segmentDurationSeconds(index int) float64 {
	if len(s.routeDef.waypointSeconds) == len(s.routeDef.Waypoints) {
		return s.routeDef.waypointSeconds[index]
	}

	if len(s.routeDef.Segments) == len(s.routeDef.Waypoints) {
		if duration := s.routeDef.Segments[index].TravelSeconds; duration > 0 {
			return float64(duration)
		}
	}

	if len(s.routeDef.SegmentTravelSeconds) == len(s.routeDef.Waypoints) {
		if duration := s.routeDef.SegmentTravelSeconds[index]; duration > 0 {
			return float64(duration)
		}
	}

	if len(s.routeDef.Segments) > 0 {
		return s.graphProfileDuration(index)
	}

	// Fallback coherente con una velocidad urbana media de 30 km/h.
	start := s.routeDef.Waypoints[index]
	end := s.routeDef.Waypoints[(index+1)%len(s.routeDef.Waypoints)]
	distance := haversineMeters(start.Lat, start.Lng, end.Lat, end.Lng)
	return math.Max(1, distance/30_000*3600)
}

func (s *BusSimulator) graphProfileDuration(index int) float64 {
	totalGraphSeconds := 0
	for _, segment := range s.routeDef.Segments {
		totalGraphSeconds += segment.TravelSeconds
	}
	if totalGraphSeconds <= 0 {
		return s.distanceProfileDuration(index)
	}

	totalDistance := 0.0
	for waypointIndex := range s.routeDef.Waypoints {
		start := s.routeDef.Waypoints[waypointIndex]
		end := s.routeDef.Waypoints[(waypointIndex+1)%len(s.routeDef.Waypoints)]
		totalDistance += haversineMeters(start.Lat, start.Lng, end.Lat, end.Lng)
	}
	if totalDistance <= 0 {
		return 1
	}

	start := s.routeDef.Waypoints[index]
	end := s.routeDef.Waypoints[(index+1)%len(s.routeDef.Waypoints)]
	segmentDistance := haversineMeters(start.Lat, start.Lng, end.Lat, end.Lng)
	return math.Max(1, float64(totalGraphSeconds)*segmentDistance/totalDistance)
}

func (s *BusSimulator) distanceProfileDuration(index int) float64 {
	start := s.routeDef.Waypoints[index]
	end := s.routeDef.Waypoints[(index+1)%len(s.routeDef.Waypoints)]
	distance := haversineMeters(start.Lat, start.Lng, end.Lat, end.Lng)
	return math.Max(1, distance/30_000*3600)
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusMeters = 6_371_000.0
	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(a))
}
