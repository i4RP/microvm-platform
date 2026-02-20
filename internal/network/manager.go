package network

import (
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"sync"

	"github.com/i4RP/microvm-platform/internal/config"
)

type Manager struct {
	cfg        *config.NetworkConfig
	allocator  *IPAllocator
	tapDevices map[string]string
	mu         sync.Mutex
	logger     *slog.Logger
}

type IPAllocator struct {
	subnet    *net.IPNet
	gateway   net.IP
	allocated map[string]net.IP
	nextIP    net.IP
	mu        sync.Mutex
}

func NewManager(cfg *config.NetworkConfig, logger *slog.Logger) (*Manager, error) {
	_, subnet, err := net.ParseCIDR(cfg.SubnetCIDR)
	if err != nil {
		return nil, fmt.Errorf("parsing subnet CIDR: %w", err)
	}

	gateway := net.ParseIP(cfg.GatewayIP)
	if gateway == nil {
		return nil, fmt.Errorf("parsing gateway IP: %s", cfg.GatewayIP)
	}

	startIP := make(net.IP, len(gateway))
	copy(startIP, gateway)
	incrementIP(startIP)

	allocator := &IPAllocator{
		subnet:    subnet,
		gateway:   gateway,
		allocated: make(map[string]net.IP),
		nextIP:    startIP,
	}

	return &Manager{
		cfg:        cfg,
		allocator:  allocator,
		tapDevices: make(map[string]string),
		logger:     logger,
	}, nil
}

func (m *Manager) Setup() error {
	if m.cfg.EnableIPv4 {
		if err := enableIPForwarding(); err != nil {
			return fmt.Errorf("enabling IP forwarding: %w", err)
		}
	}

	m.logger.Info("network manager initialized",
		"subnet", m.cfg.SubnetCIDR,
		"gateway", m.cfg.GatewayIP,
	)
	return nil
}

func (m *Manager) AllocateNetwork(vmID string) (tapDevice string, ipAddress string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ip, err := m.allocator.Allocate(vmID)
	if err != nil {
		return "", "", fmt.Errorf("allocating IP: %w", err)
	}

	tapDev := fmt.Sprintf("tap-%s", vmID[:min(len(vmID), 11)])

	if err := m.createTapDevice(tapDev, ip.String()); err != nil {
		m.allocator.Release(vmID)
		return "", "", fmt.Errorf("creating tap device: %w", err)
	}

	m.tapDevices[vmID] = tapDev

	m.logger.Info("network allocated", "vm_id", vmID, "tap", tapDev, "ip", ip.String())
	return tapDev, ip.String(), nil
}

func (m *Manager) ReleaseNetwork(vmID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if tapDev, exists := m.tapDevices[vmID]; exists {
		if err := m.deleteTapDevice(tapDev); err != nil {
			m.logger.Warn("failed to delete tap device", "tap", tapDev, "error", err)
		}
		delete(m.tapDevices, vmID)
	}

	m.allocator.Release(vmID)
	m.logger.Info("network released", "vm_id", vmID)
}

func (m *Manager) createTapDevice(name string, ipAddr string) error {
	commands := [][]string{
		{"ip", "tuntap", "add", "dev", name, "mode", "tap"},
		{"ip", "addr", "add", ipAddr + "/30", "dev", name},
		{"ip", "link", "set", "dev", name, "up"},
	}

	for _, args := range commands {
		cmd := exec.Command(args[0], args[1:]...)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("running %v: %s: %w", args, string(output), err)
		}
	}

	if err := m.setupNAT(name); err != nil {
		return fmt.Errorf("setting up NAT: %w", err)
	}

	return nil
}

func (m *Manager) deleteTapDevice(name string) error {
	cmd := exec.Command("ip", "link", "del", name)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("deleting tap device %s: %s: %w", name, string(output), err)
	}
	return nil
}

func (m *Manager) setupNAT(tapDev string) error {
	commands := [][]string{
		{"iptables", "-t", "nat", "-A", "POSTROUTING", "-o", "eth0", "-j", "MASQUERADE"},
		{"iptables", "-A", "FORWARD", "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
		{"iptables", "-A", "FORWARD", "-i", tapDev, "-o", "eth0", "-j", "ACCEPT"},
	}

	for _, args := range commands {
		cmd := exec.Command(args[0], args[1:]...)
		if output, err := cmd.CombinedOutput(); err != nil {
			m.logger.Warn("iptables command failed (may already exist)", "cmd", args, "output", string(output))
		}
	}

	return nil
}

func (a *IPAllocator) Allocate(vmID string) (net.IP, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if ip, exists := a.allocated[vmID]; exists {
		return ip, nil
	}

	ip := make(net.IP, len(a.nextIP))
	copy(ip, a.nextIP)

	if !a.subnet.Contains(ip) {
		return nil, fmt.Errorf("IP pool exhausted in subnet %s", a.subnet.String())
	}

	a.allocated[vmID] = ip
	incrementIP(a.nextIP)

	return ip, nil
}

func (a *IPAllocator) Release(vmID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.allocated, vmID)
}

func enableIPForwarding() error {
	cmd := exec.Command("sysctl", "-w", "net.ipv4.ip_forward=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sysctl: %s: %w", string(output), err)
	}
	return nil
}

func incrementIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			break
		}
	}
}
