package main

import (
	"log/slog"
	"os"
	"time"

	"azeroth-digest/cmd/cli"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/log"
)

func main() {
	logger := log.NewWithOptions(os.Stderr, log.Options{
		ReportCaller:    true,
		ReportTimestamp: true,
		TimeFormat:      time.Kitchen,
	})

	slog.SetDefault(slog.New(logger))

	azdg := cli.App{}
	ctx := kong.Parse(&azdg,
		kong.Name("azeroth-digest"),
		kong.Description("Azeroth Digest CLI."),
		kong.UsageOnError(),
	)

	if err := ctx.Run(); err != nil {
		slog.Error("azeroth-digest failed", slog.Any("err", err))
		os.Exit(1)
	}
}
