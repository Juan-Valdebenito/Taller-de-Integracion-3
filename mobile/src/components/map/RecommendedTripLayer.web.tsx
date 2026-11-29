import { CircleMarker, Polyline, Popup } from 'react-leaflet';
import type { Stop } from '../../location/geo';
import { tripSegments, type RoutePlan } from '../../api/tripPlannerApi';
import { useRouteShapes } from '../../hooks/useRouteShapes';

export function RecommendedTripLayer({ plan, stops }: { plan: RoutePlan | null; stops: readonly Stop[] }) {
  const shapes = useRouteShapes();
  if (!plan) return null;
  const byId = new Map(stops.map((stop) => [stop.id, stop]));
  // La micro va por las calles; la caminata va punteada porque es aproximada.
  const segments = tripSegments(plan.movements, stops, shapes);
  const origin = byId.get(plan.origin_stop_id);
  const destination = byId.get(plan.destination_stop_id);
  const endpoints = [
    { stop: origin, label: 'subida', color: '#15803d', fill: '#22c55e' },
    { stop: destination, label: 'bajada', color: '#b91c1c', fill: '#ef4444' },
  ];
  return <>
    {segments.map((segment, index) => (
      <Polyline
        key={`${segment.mode}-${index}`}
        positions={segment.coordinates.map(({ latitude, longitude }) => [latitude, longitude] as [number, number])}
        pathOptions={segment.mode === 'bus' ? { color: '#f97316', weight: 7, opacity: 1 } : { color: '#38bdf8', weight: 4, opacity: 0.9, dashArray: '6 9' }}
      />
    ))}
    {endpoints.map(({ stop, label, color, fill }) => stop ? <CircleMarker key={`${label}-${stop.id}`} center={[stop.latitude, stop.longitude]} radius={10} pathOptions={{ color, fillColor: fill, fillOpacity: 1, weight: 3 }}><Popup><strong>Paradero de {label}</strong><br />{stop.name}</Popup></CircleMarker> : null)}
  </>;
}
