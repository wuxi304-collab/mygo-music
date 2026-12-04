package app

import "musme/internal/player"

// The output music plays through. The app keeps the listener's choice, asks
// for it at startup, and says what the output really opened: a device that
// has gone falls back to the system's default rather than playing nothing
// into a device that is not there.

// applyAudioDevice asks for the output the settings kept, before anything
// plays.
func (a *app) applyAudioDevice() {
	if a.settings.AudioDevice == "" {
		return
	}
	if err := player.SetAudioDevice(a.settings.AudioDevice); err != nil {
		// It has gone since it was picked. Playing to the system's default
		// is better than pointing the settings at nothing, and the Output
		// row shows the default as what is chosen.
		a.settings.AudioDevice = ""
		a.settings.save()
	}
}

// outputDescription says where music plays now. The endpoint's measured rate
// and channels stay in Playback Details rather than the ordinary settings row.
func (a *app) outputDescription() string {
	o := player.CurrentAudioOutput()
	switch {
	case o.Device.ID == "":
		return T("Where music plays. What you pick is kept for next time.")
	case o.Err != "":
		return Tf("%s is not there, so music plays through the system's default.", o.Device.Name)
	}
	return Tf("Now playing through %s.", o.Device.Name)
}
