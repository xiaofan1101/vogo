package jobcenter

var executionTransitions = map[string]map[string]struct{}{
	"queued": {
		"dispatching": {}, "running": {}, "cancelled": {}, "skipped": {},
	},
	"dispatching": {
		"running": {}, "queued": {}, "timed_out": {}, "cancelling": {}, "cancelled": {},
	},
	"running": {
		"succeeded": {}, "failed": {}, "timed_out": {}, "cancelling": {}, "cancelled": {},
	},
	"cancelling": {
		"cancelled": {}, "failed": {}, "timed_out": {},
	},
	"failed":    {"queued": {}},
	"timed_out": {"queued": {}},
}

func CanTransitionExecution(from, to string) bool {
	next, ok := executionTransitions[from]
	if !ok {
		return false
	}
	_, ok = next[to]
	return ok
}

func LeaseTokenMatches(current, submitted int64) bool {
	return current > 0 && current == submitted
}

func ShouldRetry(attemptNumber, maxRetries int, status string) bool {
	if status != "failed" && status != "timed_out" {
		return false
	}
	return attemptNumber <= maxRetries
}
