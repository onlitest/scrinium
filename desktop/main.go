// Command desktop runs the "single workstation" mode (US-01).
//
// The app opens in its own window with the system webview (WebView2 on
// Windows, WebKit on macOS and Linux), without a browser and without listening
// ports: Wails routes the webview requests straight to the HTTP handler. The
// database lives in the user's data folder, not in the program folder.
package main

import (
	"context"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/onlitest/scrinium/internal/app"
	"github.com/onlitest/scrinium/internal/config"
)

// desktopPublicURL is the default public origin of the desktop app. It is the
// origin of the Wails v3 webview on Windows; on macOS and Linux the webview
// uses wails://localhost, which config rejects (http/https only). The value
// only names the embedded OpenID Provider's issuer and the redirect URI: the
// Relying Party reaches the provider in-process and the SPA logs in via fetch
// without following redirects, so it never has to match the page origin.
const desktopPublicURL = "http://wails.localhost"

func main() {
	ctx := context.Background()

	if os.Getenv("SCRINIUM_PUBLIC_URL") == "" {
		_ = os.Setenv("SCRINIUM_PUBLIC_URL", desktopPublicURL)
	}
	cfg, err := config.Load(config.ModeDesktop)
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()

	d := &Desktop{}
	d.guard = newCloseGuard(func() *application.WebviewWindow { return d.window })
	wa := application.New(application.Options{
		Name:        "Scrinium",
		Description: "Gestore della tabella di transcodifica (DM 215/2026)",
		Assets: application.AssetOptions{
			// No embedded assets: every request (SPA, /api/v1, /oidc) goes
			// through the shared handler. Wails answers /wails/runtime.js and
			// the /wails/runtime calls itself before reaching it.
			Handler: a.Handler,
		},
		// Native features exposed to the page as main.Desktop.Print and
		// main.Desktop.SaveFile (called by name through /wails/runtime.js).
		Services:   []application.Service{application.NewService(d)},
		ShouldQuit: d.guard.MayClose,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	wa.Menu.SetApplicationMenu(newMenu(wa.Browser.OpenURL))

	d.window = wa.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Scrinium",
		Width:     1200,
		Height:    800,
		MinWidth:  900,
		MinHeight: 600,
		// Opens maximised; Width and Height apply once it is restored.
		StartState: application.WindowStateMaximised,
		// The green button enters native fullscreen.
		FullscreenButtonState: application.ButtonEnabled,
		Mac: application.MacWindow{
			CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenPrimary,
		},
	})

	guardWindow(d.window, d.guard)

	if err := wa.Run(); err != nil {
		log.Fatal(err)
	}
}
