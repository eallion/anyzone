package desktopui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestThemeAutoLightDarkDoesNotRemountRows(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	alpha := zoneByID(t, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(alpha) && len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek()
	})
	tt.Advance(time.Second)

	before := tt.Stats()
	model.ApplyTheme("light")
	tt.Frame()
	if model.themeSetting.Peek() != "light" {
		t.Fatalf("theme setting = %q", model.themeSetting.Peek())
	}
	model.ApplyTheme("dark")
	tt.Frame()
	if model.themeSetting.Peek() != "dark" {
		t.Fatalf("theme setting = %q", model.themeSetting.Peek())
	}
	model.ApplyTheme("auto")
	tt.Frame()
	tt.SetDark(true)
	tt.Frame()
	tt.SetDark(false)
	tt.Frame()
	after := tt.Stats()
	if after.Made != before.Made {
		t.Fatalf("theme switch remade %d nodes, want 0", after.Made-before.Made)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("signal writes in view body/effect/memo: %v", w)
	}
}
