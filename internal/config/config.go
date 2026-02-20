package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type ServerConfig struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type FirecrackerConfig struct {
	BinaryPath   string `json:"binary_path"`
	JailerPath   string `json:"jailer_path"`
	KernelPath   string `json:"kernel_path"`
	SocketDir    string `json:"socket_dir"`
	UseJailer    bool   `json:"use_jailer"`
	ChrootBase   string `json:"chroot_base"`
	LogLevel     string `json:"log_level"`
}

type NetworkConfig struct {
	BridgeName   string `json:"bridge_name"`
	SubnetCIDR   string `json:"subnet_cidr"`
	GatewayIP    string `json:"gateway_ip"`
	DNSServers   []string `json:"dns_servers"`
	EnableIPv4   bool   `json:"enable_ipv4_forward"`
	CNIConfigDir string `json:"cni_config_dir"`
	CNIBinDir    string `json:"cni_bin_dir"`
}

type StorageConfig struct {
	ImagesDir    string `json:"images_dir"`
	OverlayDir   string `json:"overlay_dir"`
	S3Endpoint   string `json:"s3_endpoint,omitempty"`
	S3Bucket     string `json:"s3_bucket,omitempty"`
	S3Region     string `json:"s3_region,omitempty"`
}

type NodeConfig struct {
	ID              string        `json:"id"`
	MaxVMs          int           `json:"max_vms"`
	HeartbeatPeriod time.Duration `json:"heartbeat_period"`
	ControlPlaneURL string       `json:"control_plane_url"`
}

type Config struct {
	Server      ServerConfig      `json:"server"`
	Firecracker FirecrackerConfig `json:"firecracker"`
	Network     NetworkConfig     `json:"network"`
	Storage     StorageConfig     `json:"storage"`
	Node        NodeConfig        `json:"node"`
	LogLevel    string            `json:"log_level"`
}

func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Host: "0.0.0.0",
			Port: 8080,
		},
		Firecracker: FirecrackerConfig{
			BinaryPath: "/usr/local/bin/firecracker",
			JailerPath: "/usr/local/bin/jailer",
			KernelPath: "/var/lib/microvm/kernels/vmlinux",
			SocketDir:  "/tmp/microvm/sockets",
			UseJailer:  true,
			ChrootBase: "/srv/jailer",
			LogLevel:   "Warning",
		},
		Network: NetworkConfig{
			BridgeName:   "microvm0",
			SubnetCIDR:   "10.0.0.0/24",
			GatewayIP:    "10.0.0.1",
			DNSServers:   []string{"8.8.8.8", "8.8.4.4"},
			EnableIPv4:   true,
			CNIConfigDir: "/etc/cni/conf.d",
			CNIBinDir:    "/opt/cni/bin",
		},
		Storage: StorageConfig{
			ImagesDir:  "/var/lib/microvm/images",
			OverlayDir: "/var/lib/microvm/overlays",
		},
		Node: NodeConfig{
			MaxVMs:          100,
			HeartbeatPeriod: 10 * time.Second,
		},
		LogLevel: "info",
	}
}

func LoadFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	return cfg, nil
}

func LoadFromEnv() *Config {
	cfg := DefaultConfig()

	if v := os.Getenv("MICROVM_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("MICROVM_PORT"); v != "" {
		var port int
		if _, err := fmt.Sscanf(v, "%d", &port); err == nil {
			cfg.Server.Port = port
		}
	}
	if v := os.Getenv("FIRECRACKER_BIN"); v != "" {
		cfg.Firecracker.BinaryPath = v
	}
	if v := os.Getenv("FIRECRACKER_KERNEL"); v != "" {
		cfg.Firecracker.KernelPath = v
	}
	if v := os.Getenv("MICROVM_IMAGES_DIR"); v != "" {
		cfg.Storage.ImagesDir = v
	}
	if v := os.Getenv("MICROVM_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}

	return cfg
}
