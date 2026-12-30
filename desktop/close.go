package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/onlitest/scrinium/internal/closeguard"
)

// newCloseGuard returns the guard that asks before the app closes on a recovery
// sheet not verified yet (docs/specs/fetta-4.md §8.1).
func newCloseGuard(window func() *application.WebviewWindow) *closeguard.Guard {
	var guard *closeguard.Guard
	guard = closeguard.New(func() {
		dialog := application.Get().Dialog.Warning().
			SetTitle("Il foglio non è ancora verificato").
			SetMessage("Scrinium non lo salva e non potrà mostrarlo di nuovo. Se chiudi senza averlo " +
				"stampato e verificato, dovrai crearne un altro da «Backup e chiavi».").
			AttachToWindow(window())
		stay := dialog.AddButton("Resta qui").OnClick(func() { guard.Answer(false) })
		dialog.AddButton("Chiudi comunque").OnClick(func() {
			guard.Answer(true)
			go application.Get().Quit()
		})
		dialog.SetDefaultButton(stay)
		dialog.SetCancelButton(stay)
		// The question comes from the main thread, which must go on to show it.
		go dialog.Show()
	})
	return guard
}

// guardWindow keeps window open while guard holds it.
func guardWindow(window *application.WebviewWindow, guard *closeguard.Guard) {
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !guard.MayClose() {
			e.Cancel()
		}
	})
}
