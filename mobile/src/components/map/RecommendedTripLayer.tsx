import { Marker, Polyline } from 'react-native-maps';
import { StyleSheet, Text, View } from 'react-native';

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
    { stop: origin, label: 'SUBIDA', color: '#15803d' },
    { stop: destination, label: 'BAJADA', color: '#b91c1c' },
  ];
  return <>
    {segments.map((segment, index) => (
      <Polyline
        key={`${segment.mode}-${index}`}
        coordinates={segment.coordinates}
        strokeColor={segment.mode === 'bus' ? '#f97316' : '#38bdf8'}
        strokeWidth={segment.mode === 'bus' ? 7 : 4}
        lineDashPattern={segment.mode === 'bus' ? undefined : [6, 9]}
        zIndex={10}
      />
    ))}
    {endpoints.map(({ stop, label, color }) => stop ? (
      <Marker
        key={`${label}-${stop.id}`}
        coordinate={{ latitude: stop.latitude, longitude: stop.longitude }}
        anchor={{ x: 0.5, y: 1 }}
        zIndex={20}
        tracksViewChanges={false}
        accessibilityLabel={`Paradero de ${label.toLocaleLowerCase('es')}: ${stop.name}`}
      >
        <View style={styles.marker} collapsable={false}>
          <View style={[styles.label, { borderColor: color }]}>
            <Text style={[styles.labelTitle, { color }]}>{label}</Text>
            <Text style={styles.stopName} numberOfLines={1}>{stop.name}</Text>
          </View>
          <View style={[styles.dot, { backgroundColor: color }]} />
        </View>
      </Marker>
    ) : null)}
  </>;
}

const styles = StyleSheet.create({
  marker: { alignItems: 'center' },
  label: { maxWidth: 230, marginBottom: 5, paddingHorizontal: 9, paddingVertical: 5, borderWidth: 1, borderRadius: 8, backgroundColor: '#171b24' },
  labelTitle: { fontSize: 10, lineHeight: 13, fontWeight: '800' },
  stopName: { color: '#f8fafc', fontSize: 11, lineHeight: 15, fontWeight: '600' },
  dot: { width: 17, height: 17, borderRadius: 9, borderWidth: 3, borderColor: '#ffffff' },
});
