// Package profiling collects on-demand pprof profiles of the Agent process and
// streams them back to the Server over the diagnostic channel.
//
// The collector mirrors the Server's own (apps/server/internal/library/diagnostics):
// one command may select several profile types and the result is a zip with
// one <type>.pb.gz per type. CPU, mutex and block profiles share one window of
// Seconds; heap (after a GC) and goroutine snapshots are taken when the window
// ends. Mutex and block sampling is enabled only for the window and the result
// keeps only the window's delta.
package profiling

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/google/pprof/profile"
)

const (
	TypeCPU       = "cpu"
	TypeHeap      = "heap"
	TypeGoroutine = "goroutine"
	TypeMutex     = "mutex"
	TypeBlock     = "block"

	MinSeconds = 5
	MaxSeconds = 120

	// MaxFileBytes bounds one zipped collection; ChunkBytes is the raw size of
	// one uploaded chunk (base64 keeps it well under the 512 KiB message limit).
	MaxFileBytes int64 = 32 << 20
	ChunkBytes         = 256 << 10

	mutexProfileFraction = 5
	blockProfileRate     = 10000
)

// Types lists the supported profile types in their canonical order.
var Types = []string{TypeCPU, TypeHeap, TypeGoroutine, TypeMutex, TypeBlock}

var (
	// ErrCanceled reports that the Agent stopped during a collection window.
	ErrCanceled = errors.New("profile collection canceled")
	// ErrFileTooLarge reports a collection above MaxFileBytes.
	ErrFileTooLarge = errors.New("profile exceeds the size limit")

	collectMu sync.Mutex
)

func timed(profileType string) bool {
	return profileType == TypeCPU || profileType == TypeMutex || profileType == TypeBlock
}

// ValidateRequest checks a profile command: known, distinct types, and a
// window within [MinSeconds, MaxSeconds] when a timed type is selected or no
// window for snapshots only.
func ValidateRequest(types []string, seconds int) error {
	if len(types) == 0 || len(types) > len(Types) {
		return errors.New("profile types are required")
	}
	seen := make(map[string]bool, len(types))
	anyTimed := false
	for _, profileType := range types {
		if !isKnown(profileType) {
			return fmt.Errorf("unsupported profile type %q", profileType)
		}
		if seen[profileType] {
			return fmt.Errorf("duplicate profile type %q", profileType)
		}
		seen[profileType] = true
		anyTimed = anyTimed || timed(profileType)
	}
	if anyTimed && (seconds < MinSeconds || seconds > MaxSeconds) {
		return fmt.Errorf("profile seconds must be within %d-%d", MinSeconds, MaxSeconds)
	}
	if !anyTimed && seconds != 0 {
		return errors.New("snapshot profiles take no seconds")
	}
	return nil
}

func isKnown(profileType string) bool {
	for _, known := range Types {
		if profileType == known {
			return true
		}
	}
	return false
}

// CollectBundle writes a zip of the selected profiles of this process to w.
// Only one collection runs at a time per process.
func CollectBundle(ctx context.Context, types []string, seconds int, w io.Writer) error {
	collectMu.Lock()
	defer collectMu.Unlock()
	selected := make(map[string]bool, len(types))
	for _, profileType := range types {
		selected[profileType] = true
	}
	profiles := make(map[string][]byte, len(types))
	if selected[TypeCPU] || selected[TypeMutex] || selected[TypeBlock] {
		if err := collectWindow(ctx, selected, seconds, profiles); err != nil {
			return err
		}
	}
	if selected[TypeHeap] {
		runtime.GC()
		data, err := lookup("heap")
		if err != nil {
			return err
		}
		profiles[TypeHeap] = data
	}
	if selected[TypeGoroutine] {
		data, err := lookup("goroutine")
		if err != nil {
			return err
		}
		profiles[TypeGoroutine] = data
	}
	archive := zip.NewWriter(w)
	for _, profileType := range Types {
		if !selected[profileType] {
			continue
		}
		// Profiles are already gzip-compressed; store them as they are.
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: profileType + ".pb.gz", Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		if _, err := entry.Write(profiles[profileType]); err != nil {
			return err
		}
	}
	return archive.Close()
}

func collectWindow(ctx context.Context, selected map[string]bool, seconds int, profiles map[string][]byte) error {
	started := time.Now()
	if selected[TypeMutex] {
		previous := runtime.SetMutexProfileFraction(mutexProfileFraction)
		defer runtime.SetMutexProfileFraction(previous)
	}
	if selected[TypeBlock] {
		runtime.SetBlockProfileRate(blockProfileRate)
		defer runtime.SetBlockProfileRate(0)
	}
	before := map[string]*profile.Profile{}
	for _, profileType := range []string{TypeMutex, TypeBlock} {
		if !selected[profileType] {
			continue
		}
		start, err := snapshot(profileType)
		if err != nil {
			return err
		}
		before[profileType] = start
	}
	var cpu bytes.Buffer
	if selected[TypeCPU] {
		if err := pprof.StartCPUProfile(&cpu); err != nil {
			return err
		}
	}
	waitErr := wait(ctx, seconds)
	if selected[TypeCPU] {
		pprof.StopCPUProfile()
		profiles[TypeCPU] = cpu.Bytes()
	}
	if waitErr != nil {
		return waitErr
	}
	for profileType, start := range before {
		data, err := delta(start, profileType, started)
		if err != nil {
			return err
		}
		profiles[profileType] = data
	}
	return nil
}

func wait(ctx context.Context, seconds int) error {
	timer := time.NewTimer(time.Duration(seconds) * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ErrCanceled
	}
}

// delta keeps only what happened during the window: mutex and block profiles
// accumulate from process start, so the start snapshot is subtracted.
func delta(before *profile.Profile, name string, started time.Time) ([]byte, error) {
	after, err := snapshot(name)
	if err != nil {
		return nil, err
	}
	before.Scale(-1)
	merged, err := profile.Merge([]*profile.Profile{before, after})
	if err != nil {
		return nil, err
	}
	samples := merged.Sample[:0]
	for _, sample := range merged.Sample {
		for _, value := range sample.Value {
			if value != 0 {
				samples = append(samples, sample)
				break
			}
		}
	}
	merged.Sample = samples
	merged.TimeNanos, merged.DurationNanos = started.UnixNano(), time.Since(started).Nanoseconds()
	var buffer bytes.Buffer
	if err := merged.Write(&buffer); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func lookup(name string) ([]byte, error) {
	found := pprof.Lookup(name)
	if found == nil {
		return nil, fmt.Errorf("profile %q not found", name)
	}
	var buffer bytes.Buffer
	if err := found.WriteTo(&buffer, 0); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func snapshot(name string) (*profile.Profile, error) {
	data, err := lookup(name)
	if err != nil {
		return nil, err
	}
	return profile.Parse(bytes.NewReader(data))
}

// limitedBuffer collects a zipped collection in memory up to MaxFileBytes.
type limitedBuffer struct {
	bytes.Buffer
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	if int64(b.Len()+len(data)) > MaxFileBytes {
		return 0, ErrFileTooLarge
	}
	return b.Buffer.Write(data)
}
