package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
)

// Lab security status cannot be switched off and disabled development work cannot start.
func TestLabSecurityStatusIsReadOnly(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.settingsPage = "experiments"
	tt := ui.NewTester(a.settingsView, 1200, 900)
	settled(tt)
	verification, ok := tt.AccessByRole(ui.RoleSwitch, "Plugin File Checks")
	if !ok || !verification.Disabled || !verification.Checked || verification.Description == "" {
		t.Fatalf("plugin verification must be disabled and explained: %+v, present=%v", verification, ok)
	}
	migration, ok := tt.AccessByRole(ui.RoleSwitch, "Track Identity")
	if !ok || !migration.Disabled || migration.Checked {
		t.Fatalf("stable ID migration must remain unavailable: %+v, present=%v", migration, ok)
	}
	clickSettingRole(t, tt, ui.RoleSwitch, "Plugin File Checks")
	tt.Frame()
	after, _ := tt.AccessByRole(ui.RoleSwitch, "Plugin File Checks")
	if !after.Disabled || !after.Checked {
		t.Fatal("clicking plugin verification changed installer policy")
	}
}

// Lab keeps advanced lyric controls out of the first view without losing them.
func TestLabAdvancedLyricsDisclosure(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.settingsPage = "experiments"
	tt := ui.NewTester(a.settingsView, 1440, 1080)
	settled(tt)
	if _, ok := tt.Find("Stage Sparks"); ok {
		t.Fatal("advanced lyric controls should start collapsed")
	}
	if err := tt.Click("Advanced Lyrics Options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "Stage Sparks"); !ok {
		t.Fatal("advanced lyric controls did not open")
	}
	clickSettingRole(t, tt, ui.RoleSwitch, "Stage Sparks")
	tt.Frame()
	if !a.settings.StageSparks {
		t.Fatal("Stage Sparks did not apply")
	}
	if err := tt.Click("Hide Advanced Lyrics Options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Stage Sparks"); ok {
		t.Fatal("advanced lyric controls did not collapse")
	}
	if !a.settings.StageSparks {
		t.Fatal("collapsing advanced controls reset Stage Sparks")
	}
}

// Lab switches apply immediately, and reset leaves playback and safety settings alone.
func TestLabSwitchAndScopedReset(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.settingsPage = "experiments"
	a.settings.Volume, a.settings.AudioDevice, a.settings.LyricOffset = 0.37, "device-7", 250
	tt := ui.NewTester(a.settingsView, 780, 900)
	settled(tt)
	energy, ok := tt.AccessByRole(ui.RoleSwitch, "Energy Saver")
	if !ok {
		t.Fatal("Energy Saver switch is missing")
	}
	preview, ok := tt.Find("Demo Preview")
	if !ok {
		t.Fatal("the Lab preview is missing")
	}
	if energy.Bounds.Y+energy.Bounds.H > preview.Y {
		t.Fatalf("narrow Lab puts the preview before its controls: switch=%+v preview=%+v", energy.Bounds, preview)
	}
	clickSettingRole(t, tt, ui.RoleSwitch, "Energy Saver")
	tt.Frame()
	if !a.settings.LowPower {
		t.Fatal("Energy Saver did not apply")
	}
	if pulse, ok := tt.AccessByRole(ui.RoleSwitch, "Smoke on the Progress Bar"); !ok || !pulse.Disabled {
		t.Fatal("Energy Saver left a decorative effect enabled")
	}
	if r, ok := tt.Find("Restore Lab Defaults"); !ok {
		t.Fatal("Restore Lab Defaults is missing")
	} else if y := r.Y + r.H/2; y < 100 || y > 850 {
		tt.Scroll(390, 400, 0, y-400)
		tt.Frame()
	}
	if err := tt.Click("Restore Lab Defaults"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.LowPower || a.settings.Smoke || a.settings.Fog || a.settings.GrowFromCover || a.settings.StageSparks {
		t.Fatal("Lab reset left an experiment enabled")
	}
	if a.settings.Volume != 0.37 || a.settings.AudioDevice != "device-7" || a.settings.LyricOffset != 250 {
		t.Fatal("Lab reset changed playback or safety settings")
	}
}
