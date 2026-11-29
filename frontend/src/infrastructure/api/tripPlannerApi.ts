/**
 * tripPlannerApi.ts
 *
 * Cliente HTTP del planificador de viajes. Las rutas vienen de
 * GET /api/v1/recommendations/route, que exige sesión: backend-go agrega la
 * ocupación predicha, el clima y el GPS, y micro_service las ordena por costo.
 */

import { apiClient } from './apiClient';
import { climateTelemetryApi, type ClimateTelemetryRecord } from './climateTelemetryApi';

export interface Stop {
  id: string;
  name: string;
  latitude: number;
  longitude: number;
}

export interface PlannedMovement {
  from_stop_id: string;
  to_stop_id: string;
  mode: 'walk' | 'bus';
  route_id?: string;
  trip_id?: string;
  time_seconds: number;
  distance_meters: number;
}

/** Desglose del costo con que se ordenó la ruta, en segundos equivalentes. */
export interface RouteCost {
  ride: number;
  walk: number;
  wait: number;
  transfer: number;
  crowding: number;
  weather: number;
  total: number;
}

/** Una ruta recomendada. total_time_seconds no incluye la espera en el paradero. */
export interface RecommendedRoute {
  total_time_seconds: number;
  total_distance_meters: number;
  transfers: number;
  movements: PlannedMovement[];
  cost: RouteCost;
  /** Frase para el pasajero; vacía si micro_service es anterior a la explicación. */
  explanation: string;
}

export type RoutePriority = 'balanced' | 'fastest' | 'fewest_transfers' | 'least_walking';

export const ROUTE_PRIORITIES: readonly { id: RoutePriority; label: string }[] = [
  { id: 'balanced', label: 'Equilibrada' },
  { id: 'fastest', label: 'Llegar antes' },
  { id: 'fewest_transfers', label: 'Menos transbordos' },
  { id: 'least_walking', label: 'Caminar menos' },
];

export type WeatherTelemetry = ClimateTelemetryRecord;

export async function fetchWeatherTelemetry(): Promise<WeatherTelemetry[]> {
  const to = new Date();
  const from = new Date(to.getTime() - 60 * 60 * 1000);
  return climateTelemetryApi.getAll({
    from: from.toISOString(),
    to: to.toISOString(),
    limit: 20,
  });
}

export async function fetchAllStops(): Promise<Stop[]> {
  const { data } = await apiClient.get<{ stops?: Stop[] }>('/mapinfo/micro/stops?limit=1000');
  return data?.stops ?? [];
}

/** Hasta 3 rutas, de la más conveniente a la menos, según la prioridad del pasajero. */
export async function fetchRecommendedRoutes(
  origin: Stop,
  destination: Stop,
  priority: RoutePriority,
): Promise<RecommendedRoute[]> {
  const { data } = await apiClient.get<{ routes?: RecommendedRoute[] }>('/recommendations/route', {
    params: { origin_stop: origin.id, destination_stop: destination.id, priority, limit: 3 },
  });
  return data?.routes ?? [];
}

/** El mensaje de un 400 (por ejemplo, un paradero sin micros), o null. */
export function recommendationErrorMessage(error: unknown): string | null {
  const response = (error as { response?: { status?: number; data?: { error?: unknown } } })?.response;
  return response?.status === 400 && typeof response.data?.error === 'string' ? response.data.error : null;
}

/** Camino por las calles de cada tramo, por línea ("L7B") y paraderos. */
export type RouteShapes = Record<string, { from_stop_id: string; to_stop_id: string; path: [number, number][] }[]>;

/** Recorridos por las calles de las líneas. Si fallan, las rutas se dibujan rectas. */
export async function fetchRouteShapes(): Promise<RouteShapes> {
  const { data } = await apiClient.get<{ lines?: RouteShapes }>('/mapinfo/micro/route-shapes');
  return data?.lines ?? {};
}

/** Un tramo del viaje para dibujar en el mapa. */
export interface TripSegment {
  mode: 'walk' | 'bus';
  positions: [number, number][];
}

/**
 * Los tramos del viaje: en micro siguen las calles de su línea; a pie, y en micro
 * si no se conoce el camino, van en línea recta entre los paraderos.
 */
export function tripSegments(movements: readonly PlannedMovement[], stops: readonly Stop[], shapes: RouteShapes): TripSegment[] {
  const stopById = new Map(stops.map((stop) => [stop.id, stop]));
  const segments: TripSegment[] = [];
  for (const movement of movements) {
    const from = stopById.get(movement.from_stop_id);
    const to = stopById.get(movement.to_stop_id);
    const street = movement.mode === 'bus' && movement.route_id
      ? shapes[movement.route_id]?.find((leg) => leg.from_stop_id === movement.from_stop_id && leg.to_stop_id === movement.to_stop_id)
      : undefined;
    if (street && street.path.length > 1) {
      segments.push({ mode: movement.mode, positions: street.path });
    } else if (from && to) {
      segments.push({ mode: movement.mode, positions: [[from.latitude, from.longitude], [to.latitude, to.longitude]] });
    }
  }
  return segments;
}
