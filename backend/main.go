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

func main() {
	slog.SetDefault(logging.New(os.Stdout))
	var configFile, envFile, modeName, judgeArgsFile, healthcheckURL string
	var migrate bool

	flag.StringVar(&configFile, "config", "", "path to the YAML config file")
	flag.StringVar(&envFile, "env", "", "path to an environment file with secrets for local runs")
	flag.StringVar(&modeName, "mode", string(config.ModeAll), "what to run: all, api (HTTP and WebSocket) or worker (judging, problem builds, booklets)")
	flag.BoolVar(&migrate, "migrate", false, "apply the schema, resetting all data if it changed, and exit")
	flag.StringVar(&judgeArgsFile, "judge-args", "", "write the go-judge flags the config implies to this file and exit")
	flag.StringVar(&healthcheckURL, "healthcheck", "", "probe the given HTTP health URL and exit 0 on 2xx")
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
