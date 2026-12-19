//go:build windows

package tray

import (
	"time"

	"fyne.io/systray"
)

// Callbacks connect the tray menu to the Bridge.
type Callbacks struct {
	Paired  func() bool
	Pair    func() (code string, err error) // opens the 5-minute window
	Unpair  func() error
	OnQuit  func()
	Version string
	Preview bool // a -tags preview test build: labelled on the tray's status line
}

// Run shows the tray icon and blocks until Quit.
func Run(cb Callbacks) {
	systray.Run(func() { setup(cb) }, cb.OnQuit)
}

func setup(cb Callbacks) {
	systray.SetIcon(icon())
	tooltip := "Simplrr Bridge " + cb.Version
	if cb.Preview {
		tooltip += " — TEST BUILD"
	}
	systray.SetTooltip(tooltip)
	status := systray.AddMenuItem("", "")
	status.Disable()
	systray.AddSeparator()
	pair := systray.AddMenuItem("Pair new device", "Show a 6-digit code to enter in Simplrr Settings")
	unpair := systray.AddMenuItem("Unpair", "Disconnect this PC from its restaurant")
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "Stop printing from Simplrr on this PC")

	refresh := func() {
		paired := cb.Paired()
		status.SetTitle(StatusTitle(paired, cb.Preview))
		if paired {
			unpair.Enable()
		} else {
			unpair.Disable()
		}
	}
	refresh()

	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				refresh()
			case <-pair.ClickedCh:
				code, err := cb.Pair()
				if err != nil {
					go Alert("Could not start pairing: " + err.Error())
					continue
				}
				go Alert("Pairing code: " + code + "\n\nIn Simplrr, open Settings → Receipt printer → Simplrr Bridge and enter this code. It works for a few minutes; if it stops working, click Pair new device again.")
			case <-unpair.ClickedCh:
				if err := cb.Unpair(); err != nil {
					go Alert("Could not unpair: " + err.Error())
				}
				refresh()
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}
