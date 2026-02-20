package vm

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/i4RP/microvm-platform/internal/config"
	"github.com/i4RP/microvm-platform/internal/network"
	"github.com/i4RP/microvm-platform/pkg/models"
)

type Manager struct {
	cfg     *config.Config
	netMgr  *network.Manager
	vms     map[string]*VMInstance
	mu      sync.RWMutex
	logger  *slog.Logger
}

type VMInstance struct {
	VM         models.VM
	SocketPath string
	LogPath    string
	Process    *os.Process
	TapDevice  string
	cancel     context.CancelFunc
}

func NewManager(cfg *config.Config, netMgr *network.Manager, logger *slog.Logger) *Manager {
	return &Manager{
		cfg:    cfg,
		netMgr: netMgr,
		vms:    make(map[string]*VMInstance),
		logger: logger,
	}
}

func (m *Manager) CreateVM(ctx context.Context, req models.CreateVMRequest) (*models.VM, error) {
	vmID := generateVMID()

	socketDir := m.cfg.Firecracker.SocketDir
	if err := os.MkdirAll(socketDir, 0750); err != nil {
		return nil, fmt.Errorf("creating socket directory: %w", err)
	}

	overlayDir := filepath.Join(m.cfg.Storage.OverlayDir, vmID)
	if err := os.MkdirAll(overlayDir, 0750); err != nil {
		return nil, fmt.Errorf("creating overlay directory: %w", err)
	}

	rootfsPath, err := m.prepareRootFS(req.ImageID, overlayDir)
	if err != nil {
		return nil, fmt.Errorf("preparing rootfs: %w", err)
	}

	vm := models.VM{
		ID:     vmID,
		Name:   req.Name,
		Status: models.VMStatusPending,
		Config: models.VMConfig{
			VCPUs:       req.VCPUs,
			MemoryMB:    req.MemoryMB,
			KernelPath:  m.cfg.Firecracker.KernelPath,
			RootFSPath:  rootfsPath,
			NetworkMode: "tap",
		},
		CreatedAt: time.Now().UTC(),
	}

	instance := &VMInstance{
		VM:         vm,
		SocketPath: filepath.Join(socketDir, vmID+".sock"),
		LogPath:    filepath.Join(overlayDir, "firecracker.log"),
	}

	m.mu.Lock()
	m.vms[vmID] = instance
	m.mu.Unlock()

	m.logger.Info("VM created", "vm_id", vmID, "name", req.Name)
	return &vm, nil
}

func (m *Manager) StartVM(ctx context.Context, vmID string) error {
	m.mu.Lock()
	instance, exists := m.vms[vmID]
	if !exists {
		m.mu.Unlock()
		return fmt.Errorf("VM %s not found", vmID)
	}
	instance.VM.Status = models.VMStatusStarting
	m.mu.Unlock()

	tapDev, ipAddr, err := m.netMgr.AllocateNetwork(vmID)
	if err != nil {
		m.setVMError(vmID, fmt.Errorf("allocating network: %w", err))
		return err
	}
	instance.TapDevice = tapDev
	instance.VM.IPAddress = ipAddr

	vmCtx, cancel := context.WithCancel(ctx)
	instance.cancel = cancel

	if err := m.launchFirecracker(vmCtx, instance); err != nil {
		cancel()
		m.netMgr.ReleaseNetwork(vmID)
		m.setVMError(vmID, fmt.Errorf("launching firecracker: %w", err))
		return err
	}

	m.mu.Lock()
	instance.VM.Status = models.VMStatusRunning
	instance.VM.StartedAt = time.Now().UTC()
	m.mu.Unlock()

	m.logger.Info("VM started", "vm_id", vmID, "ip", ipAddr)
	return nil
}

func (m *Manager) StopVM(ctx context.Context, vmID string) error {
	m.mu.Lock()
	instance, exists := m.vms[vmID]
	if !exists {
		m.mu.Unlock()
		return fmt.Errorf("VM %s not found", vmID)
	}
	instance.VM.Status = models.VMStatusStopping
	m.mu.Unlock()

	if instance.cancel != nil {
		instance.cancel()
	}

	if instance.Process != nil {
		if err := instance.Process.Signal(syscall.SIGTERM); err != nil {
			m.logger.Warn("failed to send SIGTERM, trying SIGKILL", "vm_id", vmID, "error", err)
			if killErr := instance.Process.Kill(); killErr != nil {
				return fmt.Errorf("killing VM process: %w", killErr)
			}
		}

		done := make(chan error, 1)
		go func() {
			_, err := instance.Process.Wait()
			done <- err
		}()

		select {
		case <-done:
		case <-time.After(10 * time.Second):
			if err := instance.Process.Kill(); err != nil {
				return fmt.Errorf("force killing VM: %w", err)
			}
		}
	}

	m.netMgr.ReleaseNetwork(vmID)

	m.mu.Lock()
	instance.VM.Status = models.VMStatusStopped
	instance.VM.StoppedAt = time.Now().UTC()
	m.mu.Unlock()

	m.logger.Info("VM stopped", "vm_id", vmID)
	return nil
}

func (m *Manager) DeleteVM(ctx context.Context, vmID string) error {
	m.mu.RLock()
	instance, exists := m.vms[vmID]
	m.mu.RUnlock()

	if !exists {
		return fmt.Errorf("VM %s not found", vmID)
	}

	if instance.VM.Status == models.VMStatusRunning {
		if err := m.StopVM(ctx, vmID); err != nil {
			return fmt.Errorf("stopping VM before delete: %w", err)
		}
	}

	overlayDir := filepath.Join(m.cfg.Storage.OverlayDir, vmID)
	if err := os.RemoveAll(overlayDir); err != nil {
		m.logger.Warn("failed to remove overlay dir", "vm_id", vmID, "error", err)
	}

	if err := os.Remove(instance.SocketPath); err != nil && !os.IsNotExist(err) {
		m.logger.Warn("failed to remove socket", "vm_id", vmID, "error", err)
	}

	m.mu.Lock()
	delete(m.vms, vmID)
	m.mu.Unlock()

	m.logger.Info("VM deleted", "vm_id", vmID)
	return nil
}

func (m *Manager) GetVM(vmID string) (*models.VM, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	instance, exists := m.vms[vmID]
	if !exists {
		return nil, fmt.Errorf("VM %s not found", vmID)
	}

	vm := instance.VM
	return &vm, nil
}

func (m *Manager) ListVMs() []models.VM {
	m.mu.RLock()
	defer m.mu.RUnlock()

	vms := make([]models.VM, 0, len(m.vms))
	for _, inst := range m.vms {
		vms = append(vms, inst.VM)
	}
	return vms
}

func (m *Manager) launchFirecracker(ctx context.Context, instance *VMInstance) error {
	logFile, err := os.Create(instance.LogPath)
	if err != nil {
		return fmt.Errorf("creating log file: %w", err)
	}

	args := []string{
		"--api-sock", instance.SocketPath,
	}

	if m.cfg.Firecracker.LogLevel != "" {
		args = append(args, "--level", m.cfg.Firecracker.LogLevel)
	}

	cmd := exec.CommandContext(ctx, m.cfg.Firecracker.BinaryPath, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("starting firecracker process: %w", err)
	}

	instance.Process = cmd.Process
	instance.VM.PID = cmd.Process.Pid

	if err := m.waitForSocket(instance.SocketPath, 5*time.Second); err != nil {
		cmd.Process.Kill()
		logFile.Close()
		return fmt.Errorf("waiting for API socket: %w", err)
	}

	if err := m.configureVM(instance); err != nil {
		cmd.Process.Kill()
		logFile.Close()
		return fmt.Errorf("configuring VM: %w", err)
	}

	if err := m.startInstance(instance); err != nil {
		cmd.Process.Kill()
		logFile.Close()
		return fmt.Errorf("starting instance: %w", err)
	}

	go func() {
		defer logFile.Close()
		cmd.Wait()
		m.mu.Lock()
		if instance.VM.Status == models.VMStatusRunning {
			instance.VM.Status = models.VMStatusStopped
			instance.VM.StoppedAt = time.Now().UTC()
		}
		m.mu.Unlock()
	}()

	return nil
}

func (m *Manager) waitForSocket(socketPath string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.Dial("unix", socketPath)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for socket %s", socketPath)
}

func (m *Manager) configureVM(instance *VMInstance) error {
	socketPath := instance.SocketPath
	vmCfg := instance.VM.Config

	if err := firecrackerAPIPut(socketPath, "/boot-source", map[string]interface{}{
		"kernel_image_path": vmCfg.KernelPath,
		"boot_args":        "console=ttyS0 reboot=k panic=1 pci=off",
	}); err != nil {
		return fmt.Errorf("setting boot source: %w", err)
	}

	if err := firecrackerAPIPut(socketPath, "/drives/rootfs", map[string]interface{}{
		"drive_id":       "rootfs",
		"path_on_host":   vmCfg.RootFSPath,
		"is_root_device": true,
		"is_read_only":   false,
	}); err != nil {
		return fmt.Errorf("setting root drive: %w", err)
	}

	if err := firecrackerAPIPut(socketPath, "/machine-config", map[string]interface{}{
		"vcpu_count":  vmCfg.VCPUs,
		"mem_size_mib": vmCfg.MemoryMB,
	}); err != nil {
		return fmt.Errorf("setting machine config: %w", err)
	}

	if instance.TapDevice != "" {
		if err := firecrackerAPIPut(socketPath, "/network-interfaces/eth0", map[string]interface{}{
			"iface_id":      "eth0",
			"host_dev_name": instance.TapDevice,
		}); err != nil {
			return fmt.Errorf("setting network interface: %w", err)
		}
	}

	return nil
}

func (m *Manager) startInstance(instance *VMInstance) error {
	return firecrackerAPIPut(instance.SocketPath, "/actions", map[string]interface{}{
		"action_type": "InstanceStart",
	})
}

func (m *Manager) prepareRootFS(imageID string, overlayDir string) (string, error) {
	srcPath := filepath.Join(m.cfg.Storage.ImagesDir, imageID, "rootfs.ext4")
	if _, err := os.Stat(srcPath); err != nil {
		return "", fmt.Errorf("image rootfs not found at %s: %w", srcPath, err)
	}

	dstPath := filepath.Join(overlayDir, "rootfs.ext4")

	src, err := os.Open(srcPath)
	if err != nil {
		return "", fmt.Errorf("opening source rootfs: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return "", fmt.Errorf("creating overlay rootfs: %w", err)
	}
	defer dst.Close()

	srcInfo, err := src.Stat()
	if err != nil {
		return "", fmt.Errorf("stat source rootfs: %w", err)
	}

	if _, err := dst.ReadFrom(src); err != nil {
		return "", fmt.Errorf("copying rootfs: %w", err)
	}

	m.logger.Info("rootfs prepared", "size_mb", srcInfo.Size()/(1024*1024), "path", dstPath)
	return dstPath, nil
}

func (m *Manager) setVMError(vmID string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if instance, exists := m.vms[vmID]; exists {
		instance.VM.Status = models.VMStatusError
		instance.VM.Error = err.Error()
	}
}

func generateVMID() string {
	return fmt.Sprintf("vm-%d", time.Now().UnixNano())
}
