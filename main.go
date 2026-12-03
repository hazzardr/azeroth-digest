package main

import (
	"io"
	stdlog "log"
	"log/slog"
	"os"
	"runtime"
	"time"

	"azeroth-digest/cmd/cli"

	"github.com/alecthomas/kong"
	"github.com/charmbracelet/log"
)

// noConsole is "true" in azeroth-digest-sync.exe, the Windows build linked with -H=windowsgui so that it opens
// no console window (see .goreleaser.yml). With no console it has nowhere to print, so it logs to cli.LogPath
// instead, kong's usage and errors included. Started with no arguments, from a double-click or at sign-in, it
// runs the tray (addon tray).
var noConsole string

func main() {
	opts := []kong.Option{
		kong.Name("azeroth-digest"),
		kong.Description("Azeroth Digest CLI."),
		kong.UsageOnError(),
	}
	var logFile *cli.LogFile
	if noConsole == "true" {
		f, err := openLog()
		if err != nil {
			os.Exit(1) // nowhere to say why
		}
		logFile = f
		opts = append(opts, kong.Writers(f, f))
	}
	useLogger(logFile)

	azdg := cli.App{}
	parser := kong.Must(&azdg, opts...)
	args := os.Args[1:]
	if noConsole == "true" && len(args) == 0 {
		args = []string{"addon", "tray"} // a double-click, or the start at sign-in
	}
	ctx, err := parser.Parse(args)
	parser.FatalIfErrorf(err)

	// On Windows the tray logs to the file whichever build runs it, so its Open log shows this run. Elsewhere
	// there's no tray, and its error belongs on the terminal.
	if logFile == nil && runtime.GOOS == "windows" && ctx.Command() == "addon tray" {
		f, err := openLog()
		if err != nil {
			slog.Error("azeroth-digest failed", slog.Any("err", err))
			os.Exit(1)
		}
		logFile = f
		useLogger(logFile)
	}

	if err = ctx.Run(); err != nil {
		slog.Error("azeroth-digest failed", slog.Any("err", err))
		os.Exit(1)
	}
}

func openLog() (*cli.LogFile, error) {
	path, err := cli.LogPath()
	if err != nil {
		return nil, err
	}
	return cli.OpenLogFile(path)
}

// useLogger points slog, and the standard logger (the tray library's), at f, or at stderr when f is nil.
func useLogger(f *cli.LogFile) {
	out, timeFormat := io.Writer(os.Stderr), time.Kitchen
	if f != nil {
		out, timeFormat = f, time.DateTime // a file is read days later: the date matters
	}
	slog.SetDefault(slog.New(log.NewWithOptions(out, log.Options{
		ReportCaller:    true,
		ReportTimestamp: true,
		TimeFormat:      timeFormat,
	})))
	stdlog.SetOutput(out)
}
