package desktopui

import (
	"testing"
	"time"

	"anyzone/internal/provider"

	"github.com/egoist/mygo/ui"
)

func unlockFixtureModel(t *testing.T, model *Model, tt *ui.Tester) {
	t.Helper()
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseUnlock })
	if err := model.Unlock("1234"); err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && !model.loadingZones.Peek() && len(model.zones.Peek()) > 0 && !model.nsRunning.Peek()
	})
}

func zoneByID(t *testing.T, model *Model, id string) provider.Zone {
	t.Helper()
	for _, z := range model.zones.Peek() {
		if z.ID == id {
			return z
		}
	}
	t.Fatalf("zone %s not found", id)
	return provider.Zone{}
}

func TestModelUsesProviderFactoryAndDropsStaleZoneResponse(t *testing.T) {
	app, model, fp := testAppWithFixture(t)
	_ = app
	fp.delays["records:zone-alpha"] = 120 * time.Millisecond

	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	alpha := zoneByID(t, model, "zone-alpha")
	beta := zoneByID(t, model, "zone-beta")
	model.SwitchZone(zoneKey(alpha))
	model.SwitchZone(zoneKey(beta))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(beta) && len(model.rows.Peek()) == 2 && !model.recordsLoading.Peek()
	})

	time.Sleep(180 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := model.selectedZoneKey.Peek(); got != zoneKey(beta) {
		t.Fatalf("selected zone changed to %q after stale response", got)
	}
	if got := len(model.rows.Peek()); got != 2 {
		t.Fatalf("stale slow zone response overwrote rows: got %d rows", got)
	}
}
