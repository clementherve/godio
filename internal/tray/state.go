package tray

import (
	"github.com/clementherve/godio/internal/app"
	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/lang"
)

// iconFor picks the image. During a recording its upper dot is the microphone
// and the lower one the system sound, so a glance says which side went quiet.
func iconFor(st app.State) assets.IconState {
	switch {
	case st.Phase == app.Recording:
		return assets.Recording(st.Me.Active, st.Them.Active)
	case st.Phase != app.Idle:
		return assets.IconProcessing
	case st.Failed:
		return assets.IconError
	default:
		return assets.IconIdle
	}
}

func tooltipFor(st app.State) string {
	return short(lang.T().Tray.TooltipPrefix+st.Status, 100)
}

func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
