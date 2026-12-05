package simulation

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/domain/service"
	ws "github.com/Juan-Valdebenito/Taller-de-Integracion-3/backend-go/internal/websocket"
	"github.com/rs/zerolog/log"
)

// RunnerConfig configura el comportamiento del runner de simulación.
type RunnerConfig struct {
	// TickDuration es el intervalo entre actualizaciones de posición por bus.
	// Un valor menor produce movimiento más fluido pero mayor carga de CPU/red.
	// Recomendado: 2s para desarrollo, 5s para staging.
	TickDuration time.Duration
	// SpeedMultiplier acelera o ralentiza el reloj del recorrido sin cambiar
	// los tiempos base del grafo. Es útil para visualizar la simulación local.
	SpeedMultiplier float64
	// Clock es la hora dentro de la simulación. Si es nil, parte en la hora real
	// y avanza a SpeedMultiplier.
	Clock *SimulationClock
}

// clockLogInterval es cada cuánto tiempo real se informa la hora simulada.
const clockLogInterval = time.Minute

// Runner orquesta todos los buses simulados de todas las rutas.
// Cada bus corre en su propia goroutine con un ticker independiente.
type Runner struct {
	hub           *ws.Hub
	config        RunnerConfig
	passengerFlow *service.PassengerFlowService
	clock         *SimulationClock
}

// NewRunner crea un Runner configurado listo para iniciar la simulación.
func NewRunner(hub *ws.Hub, config RunnerConfig) *Runner {
	if config.TickDuration <= 0 {
		config.TickDuration = defaultTickDuration
	}
	if config.SpeedMultiplier <= 0 {
		config.SpeedMultiplier = 1
	}
	clock := config.Clock
	if clock == nil {
		// Con hora vacía el reloj nunca falla.
		clock, _ = NewSimulationClock("", config.SpeedMultiplier)
	}

	return &Runner{
		hub:           hub,
		config:        config,
		passengerFlow: service.NewPassengerFlowService(),
		clock:         clock,
	}
}

// Clock devuelve la hora dentro de la simulación.
func (r *Runner) Clock() *SimulationClock { return r.clock }

// logSimulatedTime informa la hora simulada cada clockLogInterval, para poder
// seguir en el log en qué parte del día va la simulación.
func (r *Runner) logSimulatedTime(ctx context.Context) {
	ticker := time.NewTicker(clockLogInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			simulatedNow := r.clock.Now()
			log.Info().Str("event", "simulation_clock").
				Str("simulated_time", simulatedNow.Format("15:04")).
				Str("traffic_level", string(TrafficLevelAt(simulatedNow))).
				Float64("travel_time_factor", math.Round(TravelTimeFactor(simulatedNow)*100)/100).
				Msg("Simulated time")
		}
	}
}

// Start lanza las goroutines de simulación para todos los buses de todas las rutas.
// Bloquea hasta que ctx sea cancelado.
//
// Los buses se escalonan en la ruta para que no salgan todos del mismo punto.
// Los IDs tienen el formato "sim-{routeID}-{n}" para distinguirlos de buses reales.
func (r *Runner) Start(ctx context.Context) {
	totalBuses := 0
	for routeOrder, route := range Routes {
		route := route // captura de variable para closure
		n := len(route.Waypoints)
		// Cada línea parte corrida una fracción distinta del intervalo entre
		// micros, para que las que comparten paradero no salgan juntas.
		lineOffset := float64(routeOrder) / float64(len(Routes))

		for i := 0; i < route.BusCount; i++ {
			busID := fmt.Sprintf("sim-%s-%d", route.ID, i+1)

			// Escalonar posición inicial: las micros se reparten a lo largo de
			// la vuelta, a intervalos de tiempo parejos.
			startIndex, secondsIntoSegment := route.startPosition(i, lineOffset)

			sim := NewBusSimulator(busID, &route, startIndex, r.hub, r.config.TickDuration)
			sim.segmentElapsed = secondsIntoSegment
			sim.passengerFlow = r.passengerFlow
			sim.speedMultiplier = r.config.SpeedMultiplier
			sim.clock = r.clock

			// Añadir pequeño delay entre buses de la misma ruta para evitar
			// que todos hagan su primer tick exactamente al mismo tiempo.
			delay := time.Duration(i*200) * time.Millisecond

			go func() {
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}

				log.Debug().Str("event", "simulation_bus_started").
					Str("bus_id", busID).Str("route", route.Name).
					Int("waypoint", startIndex+1).Int("waypoints", n).
					Msg("Simulation bus started")
				sim.Run(ctx)
			}()

			totalBuses++
		}
	}

	log.Info().Str("event", "simulation_ready").Int("buses", totalBuses).
		Int("routes", len(Routes)).
		Str("simulated_time", r.clock.Now().Format("15:04")).
		Str("traffic_level", string(TrafficLevelAt(r.clock.Now()))).
		Float64("speed_multiplier", r.config.SpeedMultiplier).
		Msg("Simulation buses active")
	go r.logSimulatedTime(ctx)
	<-ctx.Done()
	log.Info().Str("event", "simulation_stopped").Msg("Simulation stopped")
}
