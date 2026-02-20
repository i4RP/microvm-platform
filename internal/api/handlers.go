package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/i4RP/microvm-platform/pkg/models"
)

type errorResponse struct {
	Error   string `json:"error"`
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{
		Error: http.StatusText(status),
		Code:  status,
		Message: msg,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().UTC(),
		"version":   "0.1.0",
	})
}

func (s *Server) handleCreateVM(w http.ResponseWriter, r *http.Request) {
	var req models.CreateVMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.VCPUs < 1 {
		req.VCPUs = 1
	}
	if req.MemoryMB < 128 {
		req.MemoryMB = 128
	}
	if req.ImageID == "" {
		writeError(w, http.StatusBadRequest, "image_id is required")
		return
	}

	vm, err := s.vmMgr.CreateVM(r.Context(), req)
	if err != nil {
		s.logger.Error("failed to create VM", "error", err)
		s.metrics.RecordVMError()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.metrics.RecordVMCreated()
	writeJSON(w, http.StatusCreated, vm)
}

func (s *Server) handleListVMs(w http.ResponseWriter, r *http.Request) {
	vms := s.vmMgr.ListVMs()
	writeJSON(w, http.StatusOK, models.VMListResponse{
		VMs:        vms,
		TotalCount: len(vms),
	})
}

func (s *Server) handleGetVM(w http.ResponseWriter, r *http.Request) {
	vmID := r.PathValue("id")
	if vmID == "" {
		writeError(w, http.StatusBadRequest, "vm id is required")
		return
	}

	vm, err := s.vmMgr.GetVM(vmID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, vm)
}

func (s *Server) handleStartVM(w http.ResponseWriter, r *http.Request) {
	vmID := r.PathValue("id")
	if vmID == "" {
		writeError(w, http.StatusBadRequest, "vm id is required")
		return
	}

	if err := s.vmMgr.StartVM(r.Context(), vmID); err != nil {
		s.logger.Error("failed to start VM", "vm_id", vmID, "error", err)
		s.metrics.RecordVMError()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.metrics.RecordVMStarted()

	vm, _ := s.vmMgr.GetVM(vmID)
	if vm != nil {
		s.metrics.StartUsageTracking(vm.ID, vm.NodeID, vm.Config.VCPUs, vm.Config.MemoryMB)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "started", "vm_id": vmID})
}

func (s *Server) handleStopVM(w http.ResponseWriter, r *http.Request) {
	vmID := r.PathValue("id")
	if vmID == "" {
		writeError(w, http.StatusBadRequest, "vm id is required")
		return
	}

	if err := s.vmMgr.StopVM(r.Context(), vmID); err != nil {
		s.logger.Error("failed to stop VM", "vm_id", vmID, "error", err)
		s.metrics.RecordVMError()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.metrics.RecordVMStopped()
	s.metrics.StopUsageTracking(vmID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped", "vm_id": vmID})
}

func (s *Server) handleDeleteVM(w http.ResponseWriter, r *http.Request) {
	vmID := r.PathValue("id")
	if vmID == "" {
		writeError(w, http.StatusBadRequest, "vm id is required")
		return
	}

	if err := s.vmMgr.DeleteVM(r.Context(), vmID); err != nil {
		s.logger.Error("failed to delete VM", "vm_id", vmID, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.metrics.RecordVMDeleted()
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "vm_id": vmID})
}

func (s *Server) handleRegisterNode(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterNodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	node := &models.Node{
		ID:        generateNodeID(),
		Hostname:  req.Hostname,
		IPAddress: req.IPAddress,
		Port:      req.Port,
		Status:    models.NodeStatusOnline,
		Resources: req.Resources,
		Labels:    req.Labels,
		LastSeen:  time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
	}

	s.scheduler.RegisterNode(node)
	writeJSON(w, http.StatusCreated, node)
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes := s.scheduler.GetNodes()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"nodes":       nodes,
		"total_count": len(nodes),
	})
}

func (s *Server) handleListImages(w http.ResponseWriter, r *http.Request) {
	images := s.storageMgr.ListImages()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"images":      images,
		"total_count": len(images),
	})
}

func (s *Server) handleGetUsage(w http.ResponseWriter, r *http.Request) {
	records := s.metrics.GetUsageRecords()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"records":     records,
		"total_count": len(records),
	})
}

func generateNodeID() string {
	return "node-" + time.Now().Format("20060102150405")
}
