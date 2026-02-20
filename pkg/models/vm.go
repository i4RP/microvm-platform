package models

import "time"

type VMStatus string

const (
	VMStatusPending  VMStatus = "pending"
	VMStatusStarting VMStatus = "starting"
	VMStatusRunning  VMStatus = "running"
	VMStatusStopping VMStatus = "stopping"
	VMStatusStopped  VMStatus = "stopped"
	VMStatusError    VMStatus = "error"
)

type VMConfig struct {
	VCPUs       int    `json:"vcpus"`
	MemoryMB    int    `json:"memory_mb"`
	KernelPath  string `json:"kernel_path"`
	RootFSPath  string `json:"rootfs_path"`
	NetworkMode string `json:"network_mode"`
}

type VM struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Status    VMStatus  `json:"status"`
	Config    VMConfig  `json:"config"`
	NodeID    string    `json:"node_id"`
	IPAddress string    `json:"ip_address,omitempty"`
	PID       int       `json:"pid,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	StartedAt time.Time `json:"started_at,omitempty"`
	StoppedAt time.Time `json:"stopped_at,omitempty"`
	Error     string    `json:"error,omitempty"`
}

type CreateVMRequest struct {
	Name     string   `json:"name" validate:"required"`
	VCPUs    int      `json:"vcpus" validate:"min=1,max=32"`
	MemoryMB int      `json:"memory_mb" validate:"min=128,max=32768"`
	ImageID  string   `json:"image_id" validate:"required"`
	Labels   map[string]string `json:"labels,omitempty"`
}

type VMListResponse struct {
	VMs        []VM `json:"vms"`
	TotalCount int  `json:"total_count"`
}
