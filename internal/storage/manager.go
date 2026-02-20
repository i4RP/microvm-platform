package storage

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/i4RP/microvm-platform/internal/config"
	"github.com/i4RP/microvm-platform/pkg/models"
)

type Manager struct {
	cfg    *config.StorageConfig
	images map[string]*models.Image
	mu     sync.RWMutex
	logger *slog.Logger
}

func NewManager(cfg *config.StorageConfig, logger *slog.Logger) *Manager {
	return &Manager{
		cfg:    cfg,
		images: make(map[string]*models.Image),
		logger: logger,
	}
}

func (m *Manager) Init() error {
	dirs := []string{m.cfg.ImagesDir, m.cfg.OverlayDir}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("creating directory %s: %w", dir, err)
		}
	}

	if err := m.scanImages(); err != nil {
		m.logger.Warn("failed to scan existing images", "error", err)
	}

	return nil
}

func (m *Manager) RegisterImage(name string, version string, kernelPath string, rootfsPath string) (*models.Image, error) {
	if _, err := os.Stat(rootfsPath); err != nil {
		return nil, fmt.Errorf("rootfs not found at %s: %w", rootfsPath, err)
	}

	info, err := os.Stat(rootfsPath)
	if err != nil {
		return nil, fmt.Errorf("stat rootfs: %w", err)
	}

	imageID := fmt.Sprintf("%s-%s", name, version)
	imageDir := filepath.Join(m.cfg.ImagesDir, imageID)

	if err := os.MkdirAll(imageDir, 0750); err != nil {
		return nil, fmt.Errorf("creating image directory: %w", err)
	}

	image := &models.Image{
		ID:         imageID,
		Name:       name,
		Version:    version,
		KernelPath: kernelPath,
		RootFSPath: filepath.Join(imageDir, "rootfs.ext4"),
		SizeBytes:  info.Size(),
		CreatedAt:  time.Now().UTC(),
	}

	m.mu.Lock()
	m.images[imageID] = image
	m.mu.Unlock()

	metaPath := filepath.Join(imageDir, "metadata.json")
	if err := m.saveMetadata(metaPath, image); err != nil {
		return nil, fmt.Errorf("saving metadata: %w", err)
	}

	m.logger.Info("image registered", "id", imageID, "size_mb", info.Size()/(1024*1024))
	return image, nil
}

func (m *Manager) GetImage(imageID string) (*models.Image, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	image, exists := m.images[imageID]
	if !exists {
		return nil, fmt.Errorf("image %s not found", imageID)
	}
	return image, nil
}

func (m *Manager) ListImages() []*models.Image {
	m.mu.RLock()
	defer m.mu.RUnlock()

	images := make([]*models.Image, 0, len(m.images))
	for _, img := range m.images {
		images = append(images, img)
	}
	return images
}

func (m *Manager) DeleteImage(imageID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.images[imageID]; !exists {
		return fmt.Errorf("image %s not found", imageID)
	}

	imageDir := filepath.Join(m.cfg.ImagesDir, imageID)
	if err := os.RemoveAll(imageDir); err != nil {
		return fmt.Errorf("removing image directory: %w", err)
	}

	delete(m.images, imageID)
	m.logger.Info("image deleted", "id", imageID)
	return nil
}

func (m *Manager) scanImages() error {
	entries, err := os.ReadDir(m.cfg.ImagesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		metaPath := filepath.Join(m.cfg.ImagesDir, entry.Name(), "metadata.json")
		data, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}

		var image models.Image
		if err := json.Unmarshal(data, &image); err != nil {
			continue
		}

		m.images[image.ID] = &image
	}

	m.logger.Info("scanned existing images", "count", len(m.images))
	return nil
}

func (m *Manager) saveMetadata(path string, image *models.Image) error {
	data, err := json.MarshalIndent(image, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0640)
}
