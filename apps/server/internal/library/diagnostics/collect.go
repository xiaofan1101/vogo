package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/google/pprof/profile"
)

// collectMu 保证同一进程同一时间只采一份剖析：CPU 剖析不能同时开两份，锁竞争、阻塞采样率也是进程级的设置。
var collectMu sync.Mutex

// ErrCanceled 表示采集过程中被取消（进程退出）。
var ErrCanceled = errors.New("diagnostics: collection canceled")

// CollectBundle 在本进程采集一组剖析，打成 zip 写进 w，每种剖析一个 <类型>.pb.gz（gzip 压缩的 protobuf，
// go tool pprof 能直接打开）。CPU、锁竞争、阻塞共用同一个 seconds 秒的窗口同时采；窗口结束后再取堆内存
// （先做一次垃圾回收，与 go tool pprof 的 ?gc=1 一致）和协程的快照。types 需先经 NormalizeTypes 整理。
func CollectBundle(ctx context.Context, types []ProfileType, seconds int, w io.Writer) error {
	collectMu.Lock()
	defer collectMu.Unlock()
	profiles, err := collectProfiles(ctx, types, seconds)
	if err != nil {
		return err
	}
	archive := zip.NewWriter(w)
	for _, profileType := range types {
		// 剖析本身已经 gzip 压缩，zip 里直接存储，不再压缩一遍。
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: profileType.EntryName(), Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		if _, err := entry.Write(profiles[profileType]); err != nil {
			return err
		}
	}
	return archive.Close()
}

func collectProfiles(ctx context.Context, types []ProfileType, seconds int) (map[ProfileType][]byte, error) {
	selected := make(map[ProfileType]bool, len(types))
	for _, profileType := range types {
		selected[profileType] = true
	}
	profiles := make(map[ProfileType][]byte, len(types))
	if AnyTimed(types) {
		if err := collectWindow(ctx, selected, seconds, profiles); err != nil {
			return nil, err
		}
	}
	if selected[ProfileHeap] {
		runtime.GC()
		data, err := lookup("heap")
		if err != nil {
			return nil, err
		}
		profiles[ProfileHeap] = data
	}
	if selected[ProfileGoroutine] {
		data, err := lookup("goroutine")
		if err != nil {
			return nil, err
		}
		profiles[ProfileGoroutine] = data
	}
	return profiles, nil
}

// collectWindow 打开选中的按时长采集的剖析，等 seconds 秒后关闭并写进 profiles；锁竞争、阻塞只保留窗口内的增量。
func collectWindow(ctx context.Context, selected map[ProfileType]bool, seconds int, profiles map[ProfileType][]byte) error {
	started := time.Now()
	before := map[ProfileType]*profile.Profile{}
	if selected[ProfileMutex] {
		previous := runtime.SetMutexProfileFraction(MutexProfileFraction)
		defer runtime.SetMutexProfileFraction(previous)
	}
	if selected[ProfileBlock] {
		// 阻塞采样率没有读取当前值的接口；平时不开，窗口结束后关掉。
		runtime.SetBlockProfileRate(BlockProfileRate)
		defer runtime.SetBlockProfileRate(0)
	}
	for _, profileType := range []ProfileType{ProfileMutex, ProfileBlock} {
		if !selected[profileType] {
			continue
		}
		start, err := snapshot(string(profileType))
		if err != nil {
			return err
		}
		before[profileType] = start
	}
	var cpu bytes.Buffer
	if selected[ProfileCPU] {
		if err := pprof.StartCPUProfile(&cpu); err != nil {
			return err
		}
	}
	waitErr := wait(ctx, seconds)
	if selected[ProfileCPU] {
		pprof.StopCPUProfile()
		profiles[ProfileCPU] = cpu.Bytes()
	}
	if waitErr != nil {
		return waitErr
	}
	for profileType, start := range before {
		data, err := delta(start, string(profileType), started)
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

// delta 只保留采集窗口里的数据：锁竞争、阻塞剖析从进程启动起累计，用窗口结束时的一份减去开始时的一份。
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
		return nil, gerror.Newf("diagnostics: profile %q not found", name)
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
