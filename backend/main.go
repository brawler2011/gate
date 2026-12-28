package main

import (
	"errors"
	"flag"
	"log/slog"
	"os"
	// The runtime image is scratch, without a zoneinfo database for organization time zones.
	_ "time/tzdata"

	"github.com/brawler2011/gate/backend/config"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

var logLevel slog.LevelVar

func main() {
	if level, err := logging.ParseLevel(os.Getenv("LOG_LEVEL")); err == nil {
		logLevel.Set(level)
	}
	slog.SetDefault(logging.New(os.Stdout, &logLevel))
	var configFile, envFile, modeName, judgeArgsFile, healthcheckURL string
	var migrate, sweepOrphans, apply bool

	flag.StringVar(&configFile, "config", "", "path to the YAML config file")
	flag.StringVar(&envFile, "env", "", "path to an environment file with secrets for local runs")
	flag.StringVar(&modeName, "mode", string(config.ModeAll), "what to run: all, api (HTTP and WebSocket) or worker (judging, problem builds, booklets)")
	flag.BoolVar(&migrate, "migrate", false, "apply pending database migrations and exit")
	flag.StringVar(&judgeArgsFile, "judge-args", "", "write the go-judge flags the config implies to this file and exit")
	flag.StringVar(&healthcheckURL, "healthcheck", "", "probe the given HTTP health URL and exit 0 on 2xx")
	flag.BoolVar(&sweepOrphans, "sweep-orphans", false, "scan S3 for orphaned problem objects past retention (dry-run unless -apply is set)")
	flag.BoolVar(&apply, "apply", false, "apply destructive maintenance commands such as -sweep-orphans")
	flag.Parse()

	if flag.NArg() != 0 {
		slog.Error("unexpected arguments", "arguments", flag.Args())
		flag.Usage()
		os.Exit(2)
	}

	if healthcheckURL != "" {
		if err := runHealthcheck(healthcheckURL); err != nil {
			slog.Error("healthcheck failed", "url", healthcheckURL, "error", err)
			os.Exit(1)
		}
		return
	}

	if apply && !sweepOrphans {
		slog.Error("-apply requires -sweep-orphans")
		flag.Usage()
		os.Exit(2)
	}

	mode, err := config.ParseMode(modeName)
	if err != nil {
		slog.Error("invalid -mode", "error", err)
		flag.Usage()
		os.Exit(2)
	}

	switch {
	case configFile == "":
		slog.Error("missing -config")
		flag.Usage()
		os.Exit(2)
	case migrate:
		err = runMigrations(configFile, envFile)
	case sweepOrphans:
		err = runSweepOrphans(configFile, envFile, !apply)
	case judgeArgsFile != "":
		err = writeJudgeArgs(configFile, envFile, judgeArgsFile)
	default:
		err = runApp(configFile, envFile, mode)
	}

	if err == nil || errors.Is(err, os.ErrClosed) {
		return
	}

	slog.Error("application startup failed", "error", err)
	os.Exit(1)
}
