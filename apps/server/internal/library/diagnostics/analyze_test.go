package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/pprof/profile"
)

// syntheticProfile 构造一份 CPU 剖析：main → handle → parse（自身 60），main → handle（自身 30），
// main → rec → rec（递归，自身 10），另有一个取值为 0 的样本。
func syntheticProfile(t *testing.T) []byte {
	t.Helper()
	functions := map[string]*profile.Function{}
	locations := map[string]*profile.Location{}
	parsed := &profile.Profile{
		SampleType:        []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		DefaultSampleType: "cpu",
		DurationNanos:     int64(time.Second),
	}
	location := func(name string) *profile.Location {
		if existing, ok := locations[name]; ok {
			return existing
		}
		function := &profile.Function{ID: uint64(len(functions) + 1), Name: name, Filename: name + ".go"}
		functions[name] = function
		parsed.Function = append(parsed.Function, function)
		created := &profile.Location{ID: uint64(len(locations) + 1), Line: []profile.Line{{Function: function, Line: 10}}}
		locations[name] = created
		parsed.Location = append(parsed.Location, created)
		return created
	}
	sample := func(value int64, stack ...string) {
		// pprof 的样本从最内层的函数开始。
		frames := make([]*profile.Location, 0, len(stack))
		for index := len(stack) - 1; index >= 0; index-- {
			frames = append(frames, location(stack[index]))
		}
		parsed.Sample = append(parsed.Sample, &profile.Sample{Location: frames, Value: []int64{1, value}})
	}
	sample(60, "main", "handle", "parse")
	sample(30, "main", "handle")
	sample(10, "main", "rec", "rec")
	sample(0, "main", "idle")
	var buffer bytes.Buffer
	if err := parsed.Write(&buffer); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestAnalyzeComputesFlatCumAndTheFlameTree(t *testing.T) {
	analysis, err := Analyze(bytes.NewReader(syntheticProfile(t)), -1, false)
	if err != nil {
		t.Fatal(err)
	}
	if analysis.SampleIndex != 1 || analysis.Unit != "nanoseconds" || analysis.Total != 100 {
		t.Fatalf("analysis = index %d unit %s total %d; want the default cpu sample type with total 100",
			analysis.SampleIndex, analysis.Unit, analysis.Total)
	}
	top := map[string]TopItem{}
	for _, item := range analysis.Top {
		top[item.Name] = item
	}
	for name, want := range map[string]TopItem{
		"parse": {Name: "parse", Flat: 60, Cum: 60}, "handle": {Name: "handle", Flat: 30, Cum: 90},
		"main": {Name: "main", Flat: 0, Cum: 100}, "rec": {Name: "rec", Flat: 10, Cum: 10},
	} {
		if top[name] != want {
			t.Fatalf("top[%s] = %+v, want %+v (recursion counts once in cum)", name, top[name], want)
		}
	}
	if analysis.Top[0].Name != "parse" {
		t.Fatalf("top is ordered by flat, first = %s", analysis.Top[0].Name)
	}
	main := analysis.Flame.Children[0]
	if analysis.Flame.Value != 100 || main.Name != "main" || main.Value != 100 || len(main.Children) != 2 ||
		main.Children[0].Name != "handle" || main.Children[0].Value != 90 {
		t.Fatalf("flame = %+v, want main with handle (90) before rec (10)", main)
	}
	if analysis.Stacks != nil {
		t.Fatal("stacks are only listed for goroutine profiles")
	}

	counts, err := Analyze(bytes.NewReader(syntheticProfile(t)), 0, false)
	if err != nil || counts.SampleIndex != 0 || counts.Total != 4 {
		t.Fatalf("sample index 0 = %+v, %v; want the sample counts", counts, err)
	}
}

func TestPruneFlameDropsBranchesBelowTheThreshold(t *testing.T) {
	root := &FlameNode{Name: "total", Value: 1000, Children: []*FlameNode{
		{Name: "small", Value: 5},
		{Name: "big", Value: 995, Children: []*FlameNode{{Name: "tiny", Value: 4}, {Name: "kept", Value: 900}}},
	}}
	pruned := pruneFlame(root, 1000)
	if len(pruned.Children) != 1 || pruned.Children[0].Name != "big" ||
		len(pruned.Children[0].Children) != 1 || pruned.Children[0].Children[0].Name != "kept" {
		t.Fatalf("pruned = %+v, want only big → kept (0.5%% threshold)", pruned)
	}
}

func TestCollectBundleWritesEveryProfileInOneSharedWindow(t *testing.T) {
	// 制造一点锁竞争和阻塞，让窗口里有事可记。
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					mu.Lock()
					time.Sleep(time.Millisecond)
					mu.Unlock()
				}
			}
		}()
	}
	defer func() { close(stop); wg.Wait() }()

	var buffer bytes.Buffer
	started := time.Now()
	if err := CollectBundle(context.Background(), ProfileTypes, 1, &buffer); err != nil {
		t.Fatal(err)
	}
	// 三种按时长采集的剖析共用一个 1 秒的窗口，不是一种一种地采。
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("collecting every profile took %s, want one shared window", elapsed)
	}
	archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != len(ProfileTypes) {
		t.Fatalf("bundle holds %d profiles, want %d", len(archive.File), len(ProfileTypes))
	}
	for index, entry := range archive.File {
		profileType := ProfileTypes[index]
		if entry.Name != profileType.EntryName() || entry.Method != zip.Store {
			t.Fatalf("entry %d = %s (method %d), want stored %s", index, entry.Name, entry.Method, profileType.EntryName())
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		analysis, err := Analyze(reader, -1, profileType == ProfileGoroutine)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("analyze %s: %v", profileType, err)
		}
		if profileType == ProfileGoroutine && (analysis.Total < 4 || len(analysis.Stacks) == 0) {
			t.Fatalf("goroutine profile = total %d, %d stacks; want the worker goroutines", analysis.Total, len(analysis.Stacks))
		}
		// 锁竞争、阻塞何时出现在运行时的剖析里由运行时决定，这里只要求增量能写出、能解析，取值不为负。
		if analysis.Total < 0 {
			t.Fatalf("%s total = %d, want no negative values", profileType, analysis.Total)
		}
	}
	if fraction := runtime.SetMutexProfileFraction(-1); fraction != 0 {
		t.Fatalf("mutex profile fraction after collection = %d, want restored to 0", fraction)
	}
}

func TestCollectStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buffer bytes.Buffer
	if err := CollectBundle(ctx, []ProfileType{ProfileCPU, ProfileHeap}, 30, &buffer); err != ErrCanceled {
		t.Fatalf("canceled collection error = %v, want ErrCanceled", err)
	}
}

func TestNormalizeTypesOrdersAndDeduplicates(t *testing.T) {
	types, ok := NormalizeTypes([]ProfileType{ProfileHeap, ProfileCPU, ProfileHeap})
	if !ok || len(types) != 2 || types[0] != ProfileCPU || types[1] != ProfileHeap {
		t.Fatalf("NormalizeTypes = %v, %t; want [cpu heap]", types, ok)
	}
	for _, input := range [][]ProfileType{nil, {"trace"}, {ProfileCPU, "trace"}} {
		if _, ok := NormalizeTypes(input); ok {
			t.Fatalf("NormalizeTypes(%v) must be rejected", input)
		}
	}
}
