package simulation

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // incluye la zona de Chile aunque el sistema no la tenga
)

// simulationTimeZone es la zona horaria de Temuco. Las horas punta del tráfico
// se cuentan en hora de Chile, aunque el servidor corra en UTC.
const simulationTimeZone = "America/Santiago"

// SimulationClock es la hora dentro de la simulación. Parte en una hora elegida
// (o en la hora real) y avanza speedMultiplier veces más rápido que el reloj
// real, al mismo ritmo con que se mueven las micros.
type SimulationClock struct {
	simulatedStart  time.Time
	realStart       time.Time
	speedMultiplier float64
	realNow         func() time.Time
}

// NewSimulationClock crea el reloj. startTime es "HH:MM" en hora de Chile; si
// viene vacío, la simulación parte en la hora real.
func NewSimulationClock(startTime string, speedMultiplier float64) (*SimulationClock, error) {
	return newSimulationClockAt(startTime, speedMultiplier, time.Now)
}

func newSimulationClockAt(startTime string, speedMultiplier float64, realNow func() time.Time) (*SimulationClock, error) {
	if speedMultiplier <= 0 {
		speedMultiplier = 1
	}
	location := chileLocation()
	realStart := realNow()
	simulatedStart := realStart.In(location)

	if trimmedStartTime := strings.TrimSpace(startTime); trimmedStartTime != "" {
		parsedTime, err := time.Parse("15:04", trimmedStartTime)
		if err != nil {
			return nil, fmt.Errorf("SIMULATION_START_TIME debe tener el formato HH:MM, por ejemplo 07:30: %q", startTime)
		}
		simulatedStart = time.Date(simulatedStart.Year(), simulatedStart.Month(), simulatedStart.Day(),
			parsedTime.Hour(), parsedTime.Minute(), 0, 0, location)
	}

	return &SimulationClock{
		simulatedStart:  simulatedStart,
		realStart:       realStart,
		speedMultiplier: speedMultiplier,
		realNow:         realNow,
	}, nil
}

// Now devuelve la hora actual dentro de la simulación.
func (clock *SimulationClock) Now() time.Time {
	realElapsed := clock.realNow().Sub(clock.realStart)
	simulatedElapsed := time.Duration(float64(realElapsed) * clock.speedMultiplier)
	return clock.simulatedStart.Add(simulatedElapsed)
}

func chileLocation() *time.Location {
	location, err := time.LoadLocation(simulationTimeZone)
	if err != nil {
		return time.Local
	}
	return location
}
