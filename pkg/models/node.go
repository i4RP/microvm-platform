package models

import "time"

type NodeStatus string

const (
	NodeStatusOnline  NodeStatus = "online"
	NodeStatusOffline NodeStatus = "offline"
	NodeStatusDrained NodeStatus = "drained"
)

type NodeResources struct {
	TotalVCPUs    int `json:"total_vcpus"`
	UsedVCPUs     int `json:"used_vcpus"`
	TotalMemoryMB int `json:"total_memory_mb"`
	UsedMemoryMB  int `json:"used_memory_mb"`
	MaxVMs        int `json:"max_vms"`
	RunningVMs    int `json:"running_vms"`
}

type Node struct {
	ID        string        `json:"id"`
	Hostname  string        `json:"hostname"`
	IPAddress string        `json:"ip_address"`
	Port      int           `json:"port"`
	Status    NodeStatus    `json:"status"`
	Resources NodeResources `json:"resources"`
	Labels    map[string]string `json:"labels,omitempty"`
	LastSeen  time.Time     `json:"last_seen"`
	CreatedAt time.Time     `json:"created_at"`
}

type RegisterNodeRequest struct {
	Hostname  string        `json:"hostname" validate:"required"`
	IPAddress string        `json:"ip_address" validate:"required"`
	Port      int           `json:"port" validate:"required"`
	Resources NodeResources `json:"resources" validate:"required"`
	Labels    map[string]string `json:"labels,omitempty"`
}
