package models

import "time"

type Image struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Version    string    `json:"version"`
	KernelPath string    `json:"kernel_path"`
	RootFSPath string    `json:"rootfs_path"`
	SizeBytes  int64     `json:"size_bytes"`
	CreatedAt  time.Time `json:"created_at"`
}
