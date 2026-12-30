package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/onlitest/scrinium/internal/closeguard"
	"github.com/onlitest/scrinium/internal/links"
)

// errDialogCancelled is the message of the error the Windows file dialogs
// return when the user cancels it (an internal Wails error value, so it can
// only be recognised by its text). macOS and Linux return an empty path.
const errDialogCancelled = "cancelled by user"

// Desktop is registered as a Wails service: its exported methods are callable
// from the page by name as "main.Desktop.<Method>". It hosts the native
// features the WebKit webview lacks, such as window.print().
type Desktop struct {
	// window is the main window, set in main before the app runs.
	window *application.WebviewWindow
	// guard holds the closing back when the page asks for it.
	guard *closeguard.Guard
}

// Print opens the native print dialog for the current page: A4 portrait with
// 15 mm margins, matching the @page rule of the SPA's print stylesheet. The
// implementation is platform specific (print_darwin.go, print_other.go).
func (d *Desktop) Print() {
	printPage(d.window)
}

// SaveFile opens the native save dialog proposing filename and writes the
// base64-decoded (standard encoding) content to the chosen path. It replaces
// <a download>, which does nothing in the webview. It returns false without
// error when the user cancels the dialog.
func (d *Desktop) SaveFile(filename, contentBase64 string) (bool, error) {
	name := filepath.Base(filename)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return false, errors.New("save file: empty filename")
	}
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return false, fmt.Errorf("save file: decode content: %w", err)
	}
	dialog := application.Get().Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{
		CanCreateDirectories: true,
		Filename:             name,
		Title:                "Salva il file",
		Window:               d.window,
	})
	path, err := dialog.PromptForSingleSelection()
	if err != nil && err.Error() == errDialogCancelled {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("save file: dialog: %w", err)
	}
	if path == "" {
		return false, nil
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return false, fmt.Errorf("save file: write: %w", err)
	}
	return true, nil
}

// ChooseFolder opens the native folder dialog and returns the absolute path of
// the chosen folder, used for the backups. It returns "" without error when the
// user cancels the dialog.
func (d *Desktop) ChooseFolder() (string, error) {
	dialog := application.Get().Dialog.OpenFile()
	dialog.SetOptions(&application.OpenFileDialogOptions{
		CanChooseDirectories: true,
		CanChooseFiles:       false,
		CanCreateDirectories: true,
		Title:                "Scegli la cartella dei backup",
		Window:               d.window,
	})
	path, err := dialog.PromptForSingleSelection()
	if err != nil && err.Error() == errDialogCancelled {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("choose folder: dialog: %w", err)
	}
	return path, nil
}

// OpenLink opens one of the known external links with the browser or the mail
// program of the system: the webview opens neither. Any other address is an error.
func (d *Desktop) OpenLink(url string) error {
	if !links.Allowed(url) {
		return errors.New("open link: address not allowed")
	}
	if err := application.Get().Browser.OpenURL(url); err != nil {
		return fmt.Errorf("open link: %w", err)
	}
	return nil
}

// HoldClose makes the app ask before it closes, while the page shows a recovery
// sheet not verified yet.
func (d *Desktop) HoldClose(held bool) {
	d.guard.Hold(held)
}
