package main

import (
	"io"
	stdlog "log"
	"log/slog"
	"os"
	"time"

	"azeroth-digest/cmd/cli"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/log"
)

// noConsole is "true" in azeroth-digest-sync.exe, the Windows build linked with -H=windowsgui so that it opens
// no console window (see .goreleaser.yml). With no console it has nowhere to print, so it logs to cli.LogPath
// instead, kong's usage and errors and the tray library's log included. Started with no arguments, from a
// double-click or at sign-in, it runs the tray (addon tray).
var noConsole string

func main() {
	out, timeFormat := io.Writer(os.Stderr), time.Kitchen
	opts := []kong.Option{
		kong.Name("azeroth-digest"),
		kong.Description("Azeroth Digest CLI."),
		kong.UsageOnError(),
	}
	if noConsole == "true" {
		path, err := cli.LogPath()
		if err != nil {
			os.Exit(1) // nowhere to say why
		}
		f, err := cli.OpenLogFile(path)
		if err != nil {
			os.Exit(1)
		}
		out, timeFormat = f, time.DateTime // a file is read days later: the date matters
		opts = append(opts, kong.Writers(f, f))
		stdlog.SetOutput(f)
	}

	logger := log.NewWithOptions(out, log.Options{
		ReportCaller:    true,
		ReportTimestamp: true,
		TimeFormat:      timeFormat,
	})

	slog.SetDefault(slog.New(logger))

	azdg := cli.App{}
	parser := kong.Must(&azdg, opts...)
	args := os.Args[1:]
	if noConsole == "true" && len(args) == 0 {
		args = []string{"addon", "tray"} // a double-click, or the start at sign-in
	}
	ctx, err := parser.Parse(args)
	parser.FatalIfErrorf(err)

	if err = ctx.Run(); err != nil {
		slog.Error("azeroth-digest failed", slog.Any("err", err))
		os.Exit(1)
	}
}
