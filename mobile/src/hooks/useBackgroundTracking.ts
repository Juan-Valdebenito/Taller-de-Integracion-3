import { useEffect, useState } from 'react';

import { startBackgroundTracking, stopBackgroundTracking, type BackgroundTrackingStatus } from '../company/backgroundTracking';

/**
 * Mientras haya un recorrido activo, mantiene el envío de la ubicación en
 * segundo plano; al terminar (o salir de la pantalla) lo detiene.
 */
export function useBackgroundTracking(trip: { bus: { id: string }; route: { id: string } } | null): BackgroundTrackingStatus {
  const [tracking, setTracking] = useState<{ busId: string; routeId: string; status: BackgroundTrackingStatus } | null>(null);
  const busId = trip?.bus.id ?? null;
  const routeId = trip?.route.id ?? null;

  useEffect(() => {
    if (!busId || !routeId) return;
    let cancelled = false;
    void startBackgroundTracking({ busId, routeId }).then((result) => {
      if (!cancelled) setTracking({ busId, routeId, status: result });
    });
    return () => {
      cancelled = true;
      void stopBackgroundTracking();
    };
  }, [busId, routeId]);

  if (!busId || !routeId) return 'off';
  return tracking?.busId === busId && tracking.routeId === routeId ? tracking.status : 'off';
}
