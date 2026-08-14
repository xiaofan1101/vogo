//go:build windows

package agent

import "time"

func diskFreeBytes(string) (int64, error) { return 0, nil }

func openFDCount() int { return 0 }

func processCPUTime() time.Duration { return 0 }
