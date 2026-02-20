package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/i4RP/microvm-platform/internal/api"
	"github.com/i4RP/microvm-platform/internal/config"
	"github.com/i4RP/microvm-platform/internal/metrics"
	"github.com/i4RP/microvm-platform/internal/network"
	"github.com/i4RP/microvm-platform/internal/scheduler"
	"github.com/i4RP/microvm-platform/internal/storage"
	"github.com/i4RP/microvm-platform/internal/vm"
)

func main() {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	var cfg *config.Config
	if *configPath != "" {
		var err error
		cfg, err = config.LoadFromFile(*configPath)
		if err != nil {
			logger.Error("failed to load config", "error", err)
			os.Exit(1)
		}
	} else {
		cfg = config.LoadFromEnv()
	}

	netMgr, err := network.NewManager(&cfg.Network, logger)
	if err != nil {
		logger.Error("failed to create network manager", "error", err)
		os.Exit(1)
	}

	if err := netMgr.Setup(); err != nil {
		logger.Warn("network setup warning", "error", err)
	}

	storageMgr := storage.NewManager(&cfg.Storage, logger)
	if err := storageMgr.Init(); err != nil {
		logger.Error("failed to init storage", "error", err)
		os.Exit(1)
	}

	vmMgr := vm.NewManager(cfg, netMgr, logger)
	sched := scheduler.NewScheduler(scheduler.StrategyBinPack, logger)
	metricsCollector := metrics.NewCollector(logger)

	srv := api.NewServer(cfg, vmMgr, sched, storageMgr, metricsCollector, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		logger.Info("shutdown signal received")
		cancel()
		srv.Shutdown(ctx)
	}()

	logger.Info("starting microvm-platform API server",
		"host", cfg.Server.Host,
		"port", cfg.Server.Port,
	)

	if err := srv.Start(); err != nil && ctx.Err() == nil {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}
