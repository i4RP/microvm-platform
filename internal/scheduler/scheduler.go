package scheduler

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/i4RP/microvm-platform/pkg/models"
)

type Strategy string

const (
	StrategyBinPack    Strategy = "bin-pack"
	StrategySpread     Strategy = "spread"
	StrategyRoundRobin Strategy = "round-robin"
)

type Scheduler struct {
	nodes    map[string]*models.Node
	strategy Strategy
	rrIndex  int
	mu       sync.RWMutex
	logger   *slog.Logger
}

func NewScheduler(strategy Strategy, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		nodes:    make(map[string]*models.Node),
		strategy: strategy,
		logger:   logger,
	}
}

func (s *Scheduler) RegisterNode(node *models.Node) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[node.ID] = node
	s.logger.Info("node registered", "node_id", node.ID, "hostname", node.Hostname)
}

func (s *Scheduler) UnregisterNode(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.nodes, nodeID)
	s.logger.Info("node unregistered", "node_id", nodeID)
}

func (s *Scheduler) UpdateNode(node *models.Node) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[node.ID] = node
}

func (s *Scheduler) SelectNode(vcpus int, memoryMB int) (*models.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	eligible := s.filterEligibleNodes(vcpus, memoryMB)
	if len(eligible) == 0 {
		return nil, fmt.Errorf("no eligible nodes for vcpus=%d memory_mb=%d", vcpus, memoryMB)
	}

	switch s.strategy {
	case StrategyBinPack:
		return s.selectBinPack(eligible), nil
	case StrategySpread:
		return s.selectSpread(eligible), nil
	case StrategyRoundRobin:
		return s.selectRoundRobin(eligible), nil
	default:
		return s.selectBinPack(eligible), nil
	}
}

func (s *Scheduler) GetNodes() []*models.Node {
	s.mu.RLock()
	defer s.mu.RUnlock()

	nodes := make([]*models.Node, 0, len(s.nodes))
	for _, n := range s.nodes {
		nodes = append(nodes, n)
	}
	return nodes
}

func (s *Scheduler) filterEligibleNodes(vcpus int, memoryMB int) []*models.Node {
	var eligible []*models.Node
	for _, node := range s.nodes {
		if node.Status != models.NodeStatusOnline {
			continue
		}
		availVCPUs := node.Resources.TotalVCPUs - node.Resources.UsedVCPUs
		availMem := node.Resources.TotalMemoryMB - node.Resources.UsedMemoryMB
		availSlots := node.Resources.MaxVMs - node.Resources.RunningVMs

		if availVCPUs >= vcpus && availMem >= memoryMB && availSlots > 0 {
			eligible = append(eligible, node)
		}
	}
	return eligible
}

func (s *Scheduler) selectBinPack(nodes []*models.Node) *models.Node {
	var best *models.Node
	bestScore := -1.0

	for _, node := range nodes {
		usedRatio := float64(node.Resources.UsedVCPUs) / float64(node.Resources.TotalVCPUs)
		if best == nil || usedRatio > bestScore {
			best = node
			bestScore = usedRatio
		}
	}
	return best
}

func (s *Scheduler) selectSpread(nodes []*models.Node) *models.Node {
	var best *models.Node
	bestScore := 2.0

	for _, node := range nodes {
		usedRatio := float64(node.Resources.UsedVCPUs) / float64(node.Resources.TotalVCPUs)
		if best == nil || usedRatio < bestScore {
			best = node
			bestScore = usedRatio
		}
	}
	return best
}

func (s *Scheduler) selectRoundRobin(nodes []*models.Node) *models.Node {
	idx := s.rrIndex % len(nodes)
	s.rrIndex++
	return nodes[idx]
}
