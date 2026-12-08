package common

import (
	"context"
	"io"
	"mime"
	"os"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	commonApi "vogo/api/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// ProfilingTargets 把可以采集的对象和采集参数范围转成接口数据（系统监控、Agent 中心两个性能诊断页共用）。
func ProfilingTargets(targets []diagnosticservice.Target) *commonApi.ProfilingTargetsRes {
	items := make([]commonApi.ProfilingTarget, 0, len(targets))
	for _, target := range targets {
		items = append(items, commonApi.ProfilingTarget{
			Id: target.ID, Name: target.Name, Detail: target.Detail, Online: target.Online, Current: target.Current,
		})
	}
	profileTypes := make([]string, 0, len(diagnostics.ProfileTypes))
	for _, profileType := range diagnostics.ProfileTypes {
		profileTypes = append(profileTypes, string(profileType))
	}
	return &commonApi.ProfilingTargetsRes{
		Items: items, ProfileTypes: profileTypes, MinSeconds: diagnostics.MinSeconds,
		MaxSeconds: diagnostics.MaxSeconds, Seconds: diagnostics.DefaultSeconds,
	}
}

// ProfilingList 把采集列表转成接口数据。
func ProfilingList(items []diagnosticservice.Item) *commonApi.ProfilingListRes {
	result := make([]commonApi.ProfilingItem, 0, len(items))
	for _, item := range items {
		result = append(result, ProfilingItem(item))
	}
	return &commonApi.ProfilingListRes{Items: result}
}

// ProfilingItem 把一次采集转成接口数据。
func ProfilingItem(item diagnosticservice.Item) commonApi.ProfilingItem {
	return commonApi.ProfilingItem{
		Id: item.ID, TargetId: item.TargetID, TargetName: item.TargetName, ProfileTypes: ProfileTypeNames(item.ProfileTypes),
		Seconds: item.Seconds, Status: string(item.DisplayStatus), Error: item.Error, Size: item.Size,
		CreatedByName: item.CreatedByName, CreatedAt: formatProfilingTime(&item.CreatedAt),
		StartedAt: formatProfilingTime(item.StartedAt), FinishedAt: formatProfilingTime(item.FinishedAt),
		Deadline: formatProfilingTime(&item.Deadline), ExpiresAt: formatProfilingTime(&item.ExpiresAt),
	}
}

// ProfileTypeNames 把剖析类型转成接口里的字符串。
func ProfileTypeNames(types []diagnostics.ProfileType) []string {
	names := make([]string, 0, len(types))
	for _, profileType := range types {
		names = append(names, string(profileType))
	}
	return names
}

// ParseProfileTypes 把接口里的剖析类型转成内部类型（接口已校验取值）。
func ParseProfileTypes(names []string) []diagnostics.ProfileType {
	types := make([]diagnostics.ProfileType, 0, len(names))
	for _, name := range names {
		types = append(types, diagnostics.ProfileType(name))
	}
	return types
}

// ProfilingAnalysis 把一种剖析的解析结果转成接口数据。
func ProfilingAnalysis(item diagnosticservice.Item, profileType diagnostics.ProfileType, analysis *diagnostics.Analysis) *commonApi.ProfilingAnalysisRes {
	res := &commonApi.ProfilingAnalysisRes{
		Item: ProfilingItem(item), ProfileType: string(profileType),
		SampleTypes: make([]commonApi.ProfilingSampleType, 0, len(analysis.SampleTypes)),
		SampleIndex: analysis.SampleIndex, Unit: analysis.Unit, Total: analysis.Total, DurationNanos: analysis.DurationNanos,
		Top: make([]commonApi.ProfilingTopItem, 0, len(analysis.Top)), Flame: profilingFlameNode(analysis.Flame),
		Stacks: make([]commonApi.ProfilingStack, 0, len(analysis.Stacks)),
	}
	for _, sampleType := range analysis.SampleTypes {
		res.SampleTypes = append(res.SampleTypes, commonApi.ProfilingSampleType{Type: sampleType.Type, Unit: sampleType.Unit})
	}
	for _, top := range analysis.Top {
		res.Top = append(res.Top, commonApi.ProfilingTopItem{Name: top.Name, Flat: top.Flat, Cum: top.Cum})
	}
	for _, stack := range analysis.Stacks {
		res.Stacks = append(res.Stacks, commonApi.ProfilingStack{Count: stack.Count, Frames: stack.Frames})
	}
	return res
}

func profilingFlameNode(node *diagnostics.FlameNode) *commonApi.ProfilingFlameNode {
	if node == nil {
		return nil
	}
	result := &commonApi.ProfilingFlameNode{Name: node.Name, Value: node.Value}
	for _, child := range node.Children {
		result.Children = append(result.Children, profilingFlameNode(child))
	}
	return result
}

// WriteProfilingDownload 把一次采集的 zip 写进响应。
func WriteProfilingDownload(ctx context.Context, download diagnosticservice.Download) error {
	file, err := os.Open(download.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Content-Type", "application/zip")
	r.Response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": download.FileName}))
	r.Response.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	written, err := io.CopyN(r.Response.RawWriter(), file, info.Size())
	if err == io.EOF || (err == nil && written != info.Size()) {
		err = io.ErrUnexpectedEOF
	}
	return err
}

func formatProfilingTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
