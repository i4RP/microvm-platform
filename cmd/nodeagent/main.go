package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/i4RP/microvm-platform/internal/config"
	"github.com/i4RP/microvm-platform/pkg/models"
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

	hostname, _ := os.Hostname()
	nodeID := cfg.Node.ID
	if nodeID == "" {
		nodeID = fmt.Sprintf("node-%s-%d", hostname, time.Now().Unix())
	}

	totalMemMB := getTotalMemoryMB()
	totalVCPUs := runtime.NumCPU()

	regReq := models.RegisterNodeRequest{
		Hostname:  hostname,
		IPAddress: "127.0.0.1",
		Port:      cfg.Server.Port,
		Resources: models.NodeResources{
			TotalVCPUs:    totalVCPUs,
			TotalMemoryMB: totalMemMB,
			MaxVMs:        cfg.Node.MaxVMs,
		},
	}

	if cfg.Node.ControlPlaneURL != "" {
		if err := registerWithControlPlane(cfg.Node.ControlPlaneURL, regReq); err != nil {
			logger.Error("failed to register with control plane", "error", err)
		} else {
			logger.Info("registered with control plane",
				"node_id", nodeID,
				"control_plane", cfg.Node.ControlPlaneURL,
			)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if cfg.Node.ControlPlaneURL != "" {
		go heartbeatLoop(ctx, cfg, nodeID, logger)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	logger.Info("node agent started", "node_id", nodeID)
	<-sigCh
	logger.Info("node agent shutting down")
	cancel()
}

func registerWithControlPlane(controlPlaneURL string, req models.RegisterNodeRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}

	resp, err := http.Post(controlPlaneURL+"/api/v1/nodes", "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("registering node: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("registration failed with status %d", resp.StatusCode)
	}

	return nil
}

func heartbeatLoop(ctx context.Context, cfg *config.Config, nodeID string, logger *slog.Logger) {
	ticker := time.NewTicker(cfg.Node.HeartbeatPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := sendHeartbeat(cfg.Node.ControlPlaneURL, nodeID); err != nil {
				logger.Warn("heartbeat failed", "error", err)
			}
		}
	}
}

func sendHeartbeat(controlPlaneURL string, nodeID string) error {
	data, _ := json.Marshal(map[string]interface{}{
		"node_id":   nodeID,
		"timestamp": time.Now().UTC(),
		"status":    "online",
	})

	req, err := http.NewRequest(http.MethodPut, controlPlaneURL+"/api/v1/nodes/"+nodeID+"/heartbeat", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

func getTotalMemoryMB() int {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int(m.Sys / (1024 * 1024))
}
