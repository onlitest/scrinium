// Command release publishes a version of Scrinium: from the changelog to the
// download page of the website (docs/specs/rilascio.md).
//
//	release publish -version X.Y.Z [-yes]   from a Mac, through `make release`
//	release check   -tag vX.Y.Z -out DIR    first job of the tag pipeline
//	release bundle  -tag vX.Y.Z ...         release notes and release.json
//	release github  -tag vX.Y.Z ...         code and release on GitHub
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "release: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("choose a command: publish, check, bundle or github")
	}
	flags := flag.NewFlagSet(args[0], flag.ExitOnError)
	switch args[0] {
	case "publish":
		number := flags.String("version", "", "version to publish, X.Y.Z or X.Y.Z-rc.N")
		yes := flags.Bool("yes", false, "publish without asking")
		_ = flags.Parse(args[1:])
		v, err := parseVersion(*number)
		if err != nil {
			return err
		}
		return publish(ctx, v, *yes)
	case "check":
		tag := flags.String("tag", "", "tag of the pipeline")
		out := flags.String("out", "", "folder for the verified disk image")
		_ = flags.Parse(args[1:])
		v, err := parseTag(*tag)
		if err != nil {
			return err
		}
		return check(ctx, v, *out)
	case "bundle":
		tag := flags.String("tag", "", "tag of the pipeline")
		var b bundleInput
		flags.StringVar(&b.windows, "windows", "", "Windows installer")
		flags.StringVar(&b.macos, "macos", "", "macOS disk image")
		flags.StringVar(&b.packageURL, "package-url", "", "address of the folder the files are published in")
		flags.StringVar(&b.out, "out", "", "folder for the results")
		_ = flags.Parse(args[1:])
		v, err := parseTag(*tag)
		if err != nil {
			return err
		}
		return bundle(v, b)
	case "github":
		tag := flags.String("tag", "", "tag of the pipeline")
		notes := flags.String("notes", "", "file with the release notes")
		_ = flags.Parse(args[1:])
		v, err := parseTag(*tag)
		if err != nil {
			return err
		}
		return publishGitHub(ctx, v, *notes, flags.Args())
	default:
		return fmt.Errorf("unknown command %q: choose publish, check, bundle or github", args[0])
	}
}
