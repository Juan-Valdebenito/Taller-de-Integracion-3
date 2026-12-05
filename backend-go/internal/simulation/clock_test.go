package simulation

import (
	"testing"
	"time"
)

// fakeRealClock es un reloj real controlado por el test.
type fakeRealClock struct{ current time.Time }

func (fake *fakeRealClock) now() time.Time { return fake.current }

func TestSimulationClockStartsAtConfiguredHourInChile(t *testing.T) {
	realClock := &fakeRealClock{current: time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC)}
	clock, err := newSimulationClockAt("07:30", 1, realClock.now)
	if err != nil {
		t.Fatal(err)
	}

	simulatedNow := clock.Now()
	if simulatedNow.Hour() != 7 || simulatedNow.Minute() != 30 {
		t.Fatalf("la simulación debe partir a las 07:30, partió a las %s", simulatedNow.Format("15:04"))
	}
	if simulatedNow.Location().String() != simulationTimeZone {
		t.Fatalf("la hora debe estar en %s, está en %s", simulationTimeZone, simulatedNow.Location())
	}
}

func TestSimulationClockAdvancesWithSpeedMultiplier(t *testing.T) {
	realClock := &fakeRealClock{current: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	clock, err := newSimulationClockAt("07:00", 3, realClock.now)
	if err != nil {
		t.Fatal(err)
	}

	realClock.current = realClock.current.Add(10 * time.Minute)
	if got := clock.Now().Format("15:04"); got != "07:30" {
		t.Fatalf("10 minutos reales a velocidad x3 son 30 simulados: esperaba 07:30, obtuve %s", got)
	}
}

func TestSimulationClockUsesRealHourWhenStartIsEmpty(t *testing.T) {
	realStart := time.Date(2026, 12, 5, 15, 45, 0, 0, time.UTC)
	realClock := &fakeRealClock{current: realStart}
	clock, err := newSimulationClockAt("", 1, realClock.now)
	if err != nil {
		t.Fatal(err)
	}
	if !clock.Now().Equal(realStart) {
		t.Fatalf("sin hora configurada debe usar la hora real: esperaba %s, obtuve %s", realStart, clock.Now())
	}
}

func TestSimulationClockRejectsInvalidStartTime(t *testing.T) {
	for _, invalidStart := range []string{"7", "25:00", "07:61", "siete"} {
		if _, err := NewSimulationClock(invalidStart, 1); err == nil {
			t.Errorf("la hora %q debía rechazarse", invalidStart)
		}
	}
}
