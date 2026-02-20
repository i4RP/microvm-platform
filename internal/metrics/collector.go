package metrics

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type Collector struct {
	vmCreated   atomic.Int64
	vmStarted   atomic.Int64
	vmStopped   atomic.Int64
	vmDeleted   atomic.Int64
	vmErrors    atomic.Int64
	vmRunning   atomic.Int64
	apiRequests atomic.Int64

	usageRecords []UsageRecord
	mu           sync.Mutex
	logger       *slog.Logger
}

type UsageRecord struct {
	VMID      string    `json:"vm_id"`
	NodeID    string    `json:"node_id"`
	VCPUs     int       `json:"vcpus"`
	MemoryMB  int       `json:"memory_mb"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time,omitempty"`
	Duration  float64   `json:"duration_seconds,omitempty"`
}

type MetricsSummary struct {
	VMCreated   int64 `json:"vm_created"`
	VMStarted   int64 `json:"vm_started"`
	VMStopped   int64 `json:"vm_stopped"`
	VMDeleted   int64 `json:"vm_deleted"`
	VMErrors    int64 `json:"vm_errors"`
	VMRunning   int64 `json:"vm_running"`
	APIRequests int64 `json:"api_requests"`
}

func NewCollector(logger *slog.Logger) *Collector {
	return &Collector{
		logger: logger,
	}
}

func (c *Collector) RecordVMCreated()  { c.vmCreated.Add(1) }
func (c *Collector) RecordVMStarted()  { c.vmStarted.Add(1); c.vmRunning.Add(1) }
func (c *Collector) RecordVMStopped()  { c.vmStopped.Add(1); c.vmRunning.Add(-1) }
func (c *Collector) RecordVMDeleted()  { c.vmDeleted.Add(1) }
func (c *Collector) RecordVMError()    { c.vmErrors.Add(1) }
func (c *Collector) RecordAPIRequest() { c.apiRequests.Add(1) }

func (c *Collector) StartUsageTracking(vmID string, nodeID string, vcpus int, memoryMB int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.usageRecords = append(c.usageRecords, UsageRecord{
		VMID:      vmID,
		NodeID:    nodeID,
		VCPUs:     vcpus,
		MemoryMB:  memoryMB,
		StartTime: time.Now().UTC(),
	})
}

func (c *Collector) StopUsageTracking(vmID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for i := len(c.usageRecords) - 1; i >= 0; i-- {
		if c.usageRecords[i].VMID == vmID && c.usageRecords[i].EndTime.IsZero() {
			c.usageRecords[i].EndTime = time.Now().UTC()
			c.usageRecords[i].Duration = c.usageRecords[i].EndTime.Sub(c.usageRecords[i].StartTime).Seconds()
			break
		}
	}
}

func (c *Collector) GetSummary() MetricsSummary {
	return MetricsSummary{
		VMCreated:   c.vmCreated.Load(),
		VMStarted:   c.vmStarted.Load(),
		VMStopped:   c.vmStopped.Load(),
		VMDeleted:   c.vmDeleted.Load(),
		VMErrors:    c.vmErrors.Load(),
		VMRunning:   c.vmRunning.Load(),
		APIRequests: c.apiRequests.Load(),
	}
}

func (c *Collector) GetUsageRecords() []UsageRecord {
	c.mu.Lock()
	defer c.mu.Unlock()

	records := make([]UsageRecord, len(c.usageRecords))
	copy(records, c.usageRecords)
	return records
}

func (c *Collector) HTTPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		summary := c.GetSummary()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(summary)
	}
}
