package main

import (
	"io"
	"log/slog"
	"os"
	"time"

	"azeroth-digest/cmd/cli"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/log"
)

// noConsole is "true" in azeroth-digest-sync.exe, the Windows build linked with -H=windowsgui so that starting
// it at login opens no console window (see .goreleaser.yml). With no console it has nowhere to print, so it
// logs to cli.LogPath instead, kong's usage and errors included.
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
	}

	logger := log.NewWithOptions(out, log.Options{
		ReportCaller:    true,
		ReportTimestamp: true,
		TimeFormat:      timeFormat,
	})

	slog.SetDefault(slog.New(logger))

	azdg := cli.App{}
	ctx := kong.Parse(&azdg, opts...)

	if err := ctx.Run(); err != nil {
		slog.Error("azeroth-digest failed", slog.Any("err", err))
		os.Exit(1)
	}
}
