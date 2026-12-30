package main

import (
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/onlitest/scrinium/internal/links"
)

// newMenu is the default Wails menu with our own Help: the default one loads
// the Wails site in the app window, with no way back. openURL opens a page in
// the system browser.
func newMenu(openURL func(string) error) *application.Menu {
	menu := application.NewMenu()
	if runtime.GOOS != "windows" {
		menu.AddRole(application.AppMenu)
	}
	menu.AddRole(application.FileMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.ViewMenu)
	menu.AddRole(application.WindowMenu)
	help := menu.AddSubmenu("Help")
	for _, page := range []struct{ label, url string }{
		{"Guide all'uso", links.GuidesHome},
		{"Segnala un errore", links.Report},
		{"Scrinium su GitHub", links.Source},
	} {
		help.Add(page.label).OnClick(func(*application.Context) {
			if err := openURL(page.url); err != nil {
				log.Printf("open %s: %v", page.url, err)
			}
		})
	}
	return menu
}
