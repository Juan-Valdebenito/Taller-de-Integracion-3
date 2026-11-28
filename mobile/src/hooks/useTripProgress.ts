import { useEffect, useMemo, useState } from 'react';

import type { RouteStop } from '../api/companyApi';
import { advanceReached, elapsedMinutes, tripProgress, type TripProgress } from '../company/tripProgress';
import type { Coordinates } from '../location/geo';

/**
 * Avance del recorrido: recuerda el último paradero alcanzado y lo adelanta
 * con cada posición nueva de la micro. Empieza de cero al cambiar de ruta.
 */
export function useTripProgress(routeId: string, stops: readonly RouteStop[], position: Coordinates | null): TripProgress & { reached: number } {
  const [progress, setProgress] = useState<{ routeId: string; reached: number }>({ routeId, reached: -1 });

  useEffect(() => {
    void Promise.resolve().then(() => {
      setProgress((current) => {
        const reached = advanceReached(current.routeId === routeId ? current.reached : -1, stops, position);
        return current.routeId === routeId && current.reached === reached ? current : { routeId, reached };
      });
    });
  }, [routeId, stops, position]);

  const reached = progress.routeId === routeId ? progress.reached : -1;
  return useMemo(() => ({ ...tripProgress(reached, stops.length), reached }), [reached, stops.length]);
}

/** Minutos desde el inicio del recorrido, actualizados cada 15 s. */
export function useElapsedMinutes(startedAt: number, intervalMs = 15_000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), intervalMs);
    return () => clearInterval(timer);
  }, [intervalMs]);
  return elapsedMinutes(startedAt, now);
}
