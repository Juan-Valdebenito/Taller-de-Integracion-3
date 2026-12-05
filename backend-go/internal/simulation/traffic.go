package simulation

import "time"

// Perfil de tráfico de un día hábil en Temuco. Cada valor multiplica el tiempo
// base de los tramos del grafo: 1.0 es el tiempo base, 1.45 significa que el
// tramo tarda 45 % más. Son supuestos de la simulación, no datos medidos: puntas
// en la entrada (7–9 h) y salida (17–19 h) de trabajo y clases, un alza menor
// a mediodía y calles despejadas de noche.
var weekdayTravelTimeFactors = [24]float64{
	0.85, 0.85, 0.85, 0.85, 0.85, 0.90, // 00–05 h: noche
	1.00, 1.30, 1.45, 1.20, 1.05, 1.05, // 06–11 h: punta de la mañana
	1.15, 1.25, 1.15, 1.05, 1.10, 1.30, // 12–17 h: mediodía y tarde
	1.45, 1.30, 1.10, 1.00, 0.90, 0.85, // 18–23 h: punta de la tarde y noche
}

// weekendPeakShare es la parte de la congestión de un día hábil que se mantiene
// el sábado y el domingo, cuando no hay clases ni horario de oficina.
const weekendPeakShare = 0.5

// Límites de cada nivel de tráfico según el factor de tiempo de viaje.
const (
	moderateTrafficFrom  = 1.10
	congestedTrafficFrom = 1.30
)

// TrafficLevel es cómo está el tráfico en un momento, para mostrarlo.
type TrafficLevel string

const (
	TrafficFree      TrafficLevel = "fluido"
	TrafficModerate  TrafficLevel = "moderado"
	TrafficCongested TrafficLevel = "congestionado"
)

// TravelTimeFactor dice cuánto más (o menos) tardan los tramos a esa hora. Entre
// una hora y la siguiente el valor cambia de a poco según los minutos, para que
// las micros no se frenen de golpe al cambiar la hora.
func TravelTimeFactor(moment time.Time) float64 {
	hour := moment.Hour()
	nextHour := (hour + 1) % 24
	hourFraction := (float64(moment.Minute()) + float64(moment.Second())/60) / 60

	factor := weekdayTravelTimeFactors[hour] +
		(weekdayTravelTimeFactors[nextHour]-weekdayTravelTimeFactors[hour])*hourFraction

	if isWeekend(moment) && factor > 1 {
		factor = 1 + (factor-1)*weekendPeakShare
	}
	return factor
}

// TrafficLevelAt resume el factor de esa hora en fluido, moderado o congestionado.
func TrafficLevelAt(moment time.Time) TrafficLevel {
	factor := TravelTimeFactor(moment)
	switch {
	case factor >= congestedTrafficFrom:
		return TrafficCongested
	case factor >= moderateTrafficFrom:
		return TrafficModerate
	default:
		return TrafficFree
	}
}

func isWeekend(moment time.Time) bool {
	weekday := moment.Weekday()
	return weekday == time.Saturday || weekday == time.Sunday
}
