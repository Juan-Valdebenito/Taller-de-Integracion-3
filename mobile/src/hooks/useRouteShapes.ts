import { useEffect, useState } from 'react';

import { fetchRouteShapes, type RouteShapes } from '../api/tripPlannerApi';

// El recorrido de las líneas no cambia: se pide una vez para toda la app.
let cachedShapes: Promise<RouteShapes> | null = null;

/** Recorridos por las calles. Mientras cargan, o si fallan, queda vacío y las rutas se dibujan rectas. */
export function useRouteShapes(): RouteShapes {
  const [shapes, setShapes] = useState<RouteShapes>({});
  useEffect(() => {
    let active = true;
    cachedShapes ??= fetchRouteShapes().catch(() => {
      cachedShapes = null; // Se reintenta la próxima vez.
      return {};
    });
    void cachedShapes.then((result) => {
      if (active) setShapes(result);
    });
    return () => {
      active = false;
    };
  }, []);
  return shapes;
}
