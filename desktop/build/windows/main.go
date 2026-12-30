// Command windows writes the resources that the Go linker embeds in the
// Windows executable: the icon and the version information shown by Explorer.
// `make build-desktop` runs it before `go build`. With -ico it also writes the
// icon as a file, for the installer.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// iconID is the resource that Wails loads as the icon of the window.
const iconID = winres.ID(3)

// release matches the numeric part of a version tag; an untagged build, named
// after its commit, has none.
var release = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)`)

func main() {
	log.SetFlags(0)
	icon := flag.String("icon", "desktop/build/appicon.png", "PNG image of the icon")
	dir := flag.String("dir", "desktop", "folder of the main package")
	arch := flag.String("arch", "amd64", "target architecture (GOARCH)")
	appVersion := flag.String("version", "dev", "application version")
	ico := flag.String("ico", "", "also write the icon to this .ico file")
	flag.Parse()
	if err := write(*icon, *dir, *arch, *appVersion, *ico); err != nil {
		log.Fatalf("windows resources: %v", err)
	}
}

func write(iconPath, dir, arch, appVersion, ico string) error {
	f, err := os.Open(iconPath)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", iconPath, err)
	}
	icon, err := winres.NewIconFromResizedImage(img, []int{256, 128, 64, 48, 32, 24, 16})
	if err != nil {
		return err
	}
	if ico != "" {
		if err := writeICO(ico, icon); err != nil {
			return err
		}
	}
	var rs winres.ResourceSet
	if err := rs.SetIcon(iconID, icon); err != nil {
		return err
	}

	var info version.Info
	if m := release.FindStringSubmatch(appVersion); m != nil {
		info.SetFileVersion(m[1])
		info.SetProductVersion(m[1])
	}
	for key, value := range map[string]string{
		version.ProductName:      "Scrinium",
		version.FileDescription:  "Scrinium",
		version.CompanyName:      "Onlitest",
		version.OriginalFilename: "scrinium.exe",
		version.FileVersion:      appVersion,
		version.ProductVersion:   appVersion,
	} {
		if err := info.Set(version.LangDefault, key, value); err != nil {
			return err
		}
	}
	rs.SetVersionInfo(info)

	// The suffix keeps the file out of the builds for other targets.
	out, err := os.Create(filepath.Join(dir, "rsrc_windows_"+arch+".syso"))
	if err != nil {
		return err
	}
	if err := rs.WriteObject(out, winres.Arch(arch)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func writeICO(path string, icon *winres.Icon) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := icon.SaveICO(out); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
