package diagnostics

import (
	"fmt"
	"io"
	"sort"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/google/pprof/profile"
)

const (
	// topLimit 是函数排行返回的函数数，stackLimit 是协程堆栈返回的不同调用栈数。
	topLimit   = 200
	stackLimit = 200
	// flamePruneRatio 是火焰图保留的最小占比：小于总量 0.5% 的分支折叠，flameMaxNodes 限制节点总数，避免页面卡顿。
	flamePruneRatio = 0.005
	flameMaxNodes   = 5000
	flameMaxDepth   = 128
)

// SampleType 是剖析里的一种取值（例如 CPU 的 cpu/nanoseconds，堆内存的 inuse_space/bytes）。
type SampleType struct {
	Type string `json:"type"`
	Unit string `json:"unit"`
}

// TopItem 是函数排行的一行：Flat 是函数自身的占用，Cum 是含它调用的函数在内的占用。
type TopItem struct {
	Name string `json:"name"`
	Flat int64  `json:"flat"`
	Cum  int64  `json:"cum"`
}

// FlameNode 是火焰图的一个节点：从根（全部）到叶，子节点按占用从大到小。
type FlameNode struct {
	Name     string       `json:"name"`
	Value    int64        `json:"value"`
	Children []*FlameNode `json:"children,omitempty"`
}

// Stack 是协程剖析里一种调用栈和处在这个调用栈上的协程数，Frames 从最内层的函数开始。
type Stack struct {
	Count  int64    `json:"count"`
	Frames []string `json:"frames"`
}

// Analysis 是一份剖析的解析结果，供页面展示。
type Analysis struct {
	SampleTypes   []SampleType `json:"sampleTypes"`
	SampleIndex   int          `json:"sampleIndex"`
	Unit          string       `json:"unit"`
	Total         int64        `json:"total"`
	DurationNanos int64        `json:"durationNanos"`
	Top           []TopItem    `json:"top"`
	Flame         *FlameNode   `json:"flame"`
	Stacks        []Stack      `json:"stacks,omitempty"`
}

// Analyze 解析一份 pprof 剖析：sampleIndex 选用哪种取值，小于 0 时用剖析的默认取值（CPU 是 cpu，堆内存是 inuse_space）。
// withStacks 为 true 时（协程剖析）另外按调用栈列出协程数。
func Analyze(r io.Reader, sampleIndex int, withStacks bool) (*Analysis, error) {
	parsed, err := profile.Parse(r)
	if err != nil {
		return nil, err
	}
	if len(parsed.SampleType) == 0 {
		return nil, gerror.New("diagnostics: profile has no sample types")
	}
	if sampleIndex < 0 || sampleIndex >= len(parsed.SampleType) {
		sampleIndex = defaultSampleIndex(parsed)
	}
	analysis := &Analysis{
		SampleTypes: make([]SampleType, 0, len(parsed.SampleType)), SampleIndex: sampleIndex,
		Unit: parsed.SampleType[sampleIndex].Unit, DurationNanos: parsed.DurationNanos,
	}
	for _, sampleType := range parsed.SampleType {
		analysis.SampleTypes = append(analysis.SampleTypes, SampleType{Type: sampleType.Type, Unit: sampleType.Unit})
	}
	flat, cum := map[string]int64{}, map[string]int64{}
	root := &FlameNode{Name: "total"}
	for _, sample := range parsed.Sample {
		value := sample.Value[sampleIndex]
		if value == 0 {
			continue
		}
		analysis.Total += value
		frames := sampleFrames(sample, false)
		if len(frames) == 0 {
			continue
		}
		flat[frames[len(frames)-1]] += value
		seen := make(map[string]bool, len(frames))
		node := root
		for depth, frame := range frames {
			if !seen[frame] {
				seen[frame] = true
				cum[frame] += value
			}
			if depth < flameMaxDepth {
				node = childNode(node, frame)
				node.Value += value
			}
		}
	}
	root.Value = analysis.Total
	analysis.Top = topItems(flat, cum)
	analysis.Flame = pruneFlame(root, analysis.Total)
	if withStacks {
		analysis.Stacks = stacks(parsed, sampleIndex)
	}
	return analysis, nil
}

func defaultSampleIndex(parsed *profile.Profile) int {
	if parsed.DefaultSampleType != "" {
		for index, sampleType := range parsed.SampleType {
			if sampleType.Type == parsed.DefaultSampleType {
				return index
			}
		}
	}
	return len(parsed.SampleType) - 1
}

// sampleFrames 返回一个样本的调用栈，从最外层（main、goroutine 起点）到最内层；内联的函数各算一层。
// withLines 为 true 时带上文件和行号（协程堆栈用）。
func sampleFrames(sample *profile.Sample, withLines bool) []string {
	frames := make([]string, 0, len(sample.Location)*2)
	for index := len(sample.Location) - 1; index >= 0; index-- {
		location := sample.Location[index]
		if len(location.Line) == 0 {
			frames = append(frames, fmt.Sprintf("0x%x", location.Address))
			continue
		}
		for line := len(location.Line) - 1; line >= 0; line-- {
			frames = append(frames, frameName(location.Line[line], withLines))
		}
	}
	return frames
}

func frameName(line profile.Line, withLines bool) string {
	name := "?"
	if line.Function != nil && line.Function.Name != "" {
		name = line.Function.Name
	}
	if withLines && line.Function != nil && line.Function.Filename != "" {
		return fmt.Sprintf("%s (%s:%d)", name, line.Function.Filename, line.Line)
	}
	return name
}

func childNode(parent *FlameNode, name string) *FlameNode {
	for _, child := range parent.Children {
		if child.Name == name {
			return child
		}
	}
	child := &FlameNode{Name: name}
	parent.Children = append(parent.Children, child)
	return child
}

func topItems(flat, cum map[string]int64) []TopItem {
	items := make([]TopItem, 0, len(cum))
	for name, value := range cum {
		items = append(items, TopItem{Name: name, Flat: flat[name], Cum: value})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Flat != items[j].Flat {
			return items[i].Flat > items[j].Flat
		}
		if items[i].Cum != items[j].Cum {
			return items[i].Cum > items[j].Cum
		}
		return items[i].Name < items[j].Name
	})
	if len(items) > topLimit {
		items = items[:topLimit]
	}
	return items
}

// pruneFlame 折叠占比太小的分支，子节点按占用从大到小排列，节点总数不超过 flameMaxNodes。
func pruneFlame(root *FlameNode, total int64) *FlameNode {
	threshold := int64(float64(total) * flamePruneRatio)
	nodes := 0
	var prune func(node *FlameNode)
	prune = func(node *FlameNode) {
		kept := node.Children[:0]
		for _, child := range node.Children {
			if child.Value > threshold && child.Value > 0 {
				kept = append(kept, child)
			}
		}
		sort.Slice(kept, func(i, j int) bool { return kept[i].Value > kept[j].Value })
		node.Children = kept
		for index, child := range node.Children {
			nodes++
			if nodes >= flameMaxNodes {
				node.Children = node.Children[:index+1]
				child.Children = nil
				return
			}
			prune(child)
		}
	}
	prune(root)
	return root
}

func stacks(parsed *profile.Profile, sampleIndex int) []Stack {
	counts := map[string]*Stack{}
	for _, sample := range parsed.Sample {
		frames := sampleFrames(sample, true)
		for left, right := 0, len(frames)-1; left < right; left, right = left+1, right-1 {
			frames[left], frames[right] = frames[right], frames[left]
		}
		key := fmt.Sprint(frames)
		if existing, ok := counts[key]; ok {
			existing.Count += sample.Value[sampleIndex]
			continue
		}
		counts[key] = &Stack{Count: sample.Value[sampleIndex], Frames: frames}
	}
	result := make([]Stack, 0, len(counts))
	for _, stack := range counts {
		result = append(result, *stack)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })
	if len(result) > stackLimit {
		result = result[:stackLimit]
	}
	return result
}
