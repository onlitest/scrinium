//go:build !darwin

package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// printPage uses the Wails print dialog: on Windows and Linux the webview's
// own dialog honours the @page rule of the print stylesheet.
func printPage(w *application.WebviewWindow) {
	if w == nil {
		return
	}
	if err := w.Print(); err != nil {
		log.Printf("print: %v", err)
	}
}
