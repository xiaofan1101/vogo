package jobcenter

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"math/big"
	"sort"
	"time"
)

type AgentCandidate struct {
	ID             int64
	Online         bool
	Draining       bool
	Capacity       int
	AvailableSlots int
	Running        int
	DispatchCount  int64
	LastAssignedAt interface{ UnixNano() int64 }
}

// preferredAgentClaimWindow 是分片可领取后只让首选节点认领的时间。过了这段时间，环境内任何符合条件的节点都能认领，
// 首选节点只发心跳、从不领取也钉不住分片。Agent 默认长轮询 25 秒（apps/agent/task 的 config.go），60 秒覆盖两轮。
const preferredAgentClaimWindow = 60 * time.Second

func SelectAgents(strategy string, candidates []AgentCandidate, hashKey string, cursor uint64) []AgentCandidate {
	available := make([]AgentCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Draining || !candidate.Online {
			continue
		}
		available = append(available, candidate)
	}
	if len(available) == 0 {
		return []AgentCandidate{}
	}
	sort.SliceStable(available, func(i, j int) bool { return available[i].ID < available[j].ID })

	switch strategy {
	case "sharding_broadcast":
		return available
	case "last":
		return []AgentCandidate{available[len(available)-1]}
	case "round_robin":
		return []AgentCandidate{available[int(cursor%uint64(len(available)))]}
	case "random":
		value, err := rand.Int(rand.Reader, big.NewInt(int64(len(available))))
		if err != nil {
			return []AgentCandidate{available[int(cursor%uint64(len(available)))]}
		}
		return []AgentCandidate{available[value.Int64()]}
	case "consistent_hash":
		return []AgentCandidate{available[rendezvousIndex(available, hashKey)]}
	case "lfu":
		sort.SliceStable(available, func(i, j int) bool {
			if available[i].DispatchCount == available[j].DispatchCount {
				return available[i].ID < available[j].ID
			}
			return available[i].DispatchCount < available[j].DispatchCount
		})
	case "lru":
		sort.SliceStable(available, func(i, j int) bool {
			return assignedUnixNano(available[i]) < assignedUnixNano(available[j])
		})
	case "busyover":
		sort.SliceStable(available, func(i, j int) bool {
			left := available[i].AvailableSlots
			right := available[j].AvailableSlots
			if left == right {
				return available[i].Running < available[j].Running
			}
			return left > right
		})
	case "first", "failover", "":
	default:
		return []AgentCandidate{}
	}
	return []AgentCandidate{available[0]}
}

func SelectRetryAgent(strategy string, candidates []AgentCandidate, previousAgentID int64) int64 {
	switch strategy {
	case "failover":
		filtered := make([]AgentCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.ID != previousAgentID && candidate.AvailableSlots > 0 {
				filtered = append(filtered, candidate)
			}
		}
		selected := SelectAgents("first", filtered, "", 0)
		if len(selected) > 0 {
			return selected[0].ID
		}
	case "busyover":
		filtered := make([]AgentCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.AvailableSlots > 0 {
				filtered = append(filtered, candidate)
			}
		}
		selected := SelectAgents("busyover", filtered, "", 0)
		if len(selected) > 0 {
			return selected[0].ID
		}
	}
	return 0
}

func assignedUnixNano(candidate AgentCandidate) int64 {
	if candidate.LastAssignedAt == nil {
		return 0
	}
	return candidate.LastAssignedAt.UnixNano()
}

func rendezvousIndex(candidates []AgentCandidate, key string) int {
	bestIndex := 0
	var bestScore uint64
	for index, candidate := range candidates {
		payload := make([]byte, len(key)+8)
		copy(payload, key)
		binary.BigEndian.PutUint64(payload[len(key):], uint64(candidate.ID))
		digest := sha256.Sum256(payload)
		score := binary.BigEndian.Uint64(digest[:8])
		if index == 0 || score > bestScore {
			bestIndex, bestScore = index, score
		}
	}
	return bestIndex
}
