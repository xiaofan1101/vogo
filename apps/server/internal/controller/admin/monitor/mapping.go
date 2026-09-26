// Package monitor contains the admin monitoring controller and its API mappings.
package monitor

import (
	v1 "vogo/api/admin/monitor"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapLoginLogListInput(req *v1.LoginLogListReq) *model.LoginLogListInput {
	return &model.LoginLogListInput{Page: req.Page, PageSize: req.PageSize, Username: req.Username, Ip: req.Ip, Status: req.Status, BeginTime: req.BeginTime, EndTime: req.EndTime}
}

func mapLoginLogListOutput(output *model.LoginLogListOutput) *v1.LoginLogListRes {
	items := make([]v1.LoginLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.LoginLogItem{Id: item.Id, Username: item.Username, Ip: item.Ip, Location: item.Location, Browser: item.Browser, Os: item.Os, Status: item.Status, Msg: item.Msg, LoginTime: item.LoginTime})
	}
	return &v1.LoginLogListRes{Items: items, Total: output.Total}
}

func mapOperLogListInput(req *v1.OperLogListReq) *model.OperLogListInput {
	return &model.OperLogListInput{Page: req.Page, PageSize: req.PageSize, Title: req.Title, Username: req.Username, Status: req.Status, BeginTime: req.BeginTime, EndTime: req.EndTime}
}

func mapOperLogListOutput(output *model.OperLogListOutput) *v1.OperLogListRes {
	items := make([]v1.OperLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.OperLogItem{Id: item.Id, Title: item.Title, Method: item.Method, Url: item.Url, Ip: item.Ip, UserAgent: item.UserAgent, RequestBody: item.RequestBody, ResponseBody: item.ResponseBody, Status: item.Status, Duration: item.Duration, UserId: item.UserId, Username: item.Username, CreatedAt: item.CreatedAt})
	}
	return &v1.OperLogListRes{Items: items, Total: output.Total}
}

func mapCronListInput(req *v1.CronListReq) *model.CronListInput {
	return &model.CronListInput{Filters: req.Filters, InvokeTarget: req.InvokeTarget, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, GroupName: req.GroupName, Status: req.Status}
}

func mapCronListOutput(output *model.CronListOutput) *v1.CronListRes {
	items := make([]v1.CronItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CronItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, GroupName: item.GroupName, InvokeTarget: item.InvokeTarget, CronExpression: item.CronExpression, MisfirePolicy: item.MisfirePolicy, Concurrent: item.Concurrent, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return &v1.CronListRes{Items: items, Total: output.Total}
}

func mapCronEditInput(req *v1.CronEditReq) *model.CronEditInput {
	return &model.CronEditInput{Id: req.Id, Name: req.Name, GroupName: req.GroupName, InvokeTarget: req.InvokeTarget, CronExpression: req.CronExpression, MisfirePolicy: req.MisfirePolicy, Concurrent: req.Concurrent, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapOnlineListOutput(output *model.OnlineListOutput) *v1.OnlineListRes {
	items := make([]v1.OnlineItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.OnlineItem{UserId: item.UserId, Username: item.Username, RealName: item.RealName, Ip: item.Ip, UserAgent: item.UserAgent, LoginTime: item.LoginTime})
	}
	return &v1.OnlineListRes{Items: items, Total: output.Total}
}

func mapServerInfoOutput(output *model.ServerInfoOutput) *v1.ServerInfoRes {
	slowItems := make([]v1.SlowRequestItem, 0, len(output.SlowRequests.Items))
	for _, item := range output.SlowRequests.Items {
		slowItems = append(slowItems, v1.SlowRequestItem{Method: item.Method, Url: item.Url, Status: item.Status, Duration: item.Duration, Username: item.Username, CreatedAt: item.CreatedAt})
	}
	return &v1.ServerInfoRes{
		Os:           v1.OsInfo{Hostname: output.Os.Hostname, Os: output.Os.Os, Arch: output.Os.Arch},
		Runtime:      v1.RuntimeInfo{GoVersion: output.Runtime.GoVersion, GoroutineNum: output.Runtime.GoroutineNum, CpuNum: output.Runtime.CpuNum, Uptime: output.Runtime.Uptime},
		Memory:       v1.MemoryInfo{Alloc: output.Memory.Alloc, TotalAlloc: output.Memory.TotalAlloc, Sys: output.Memory.Sys, NumGC: output.Memory.NumGC},
		Cpu:          v1.CpuInfo{Available: output.Cpu.Available, UsagePercent: output.Cpu.UsagePercent, UserSeconds: output.Cpu.UserSeconds, SystemSeconds: output.Cpu.SystemSeconds},
		Disk:         v1.DiskInfo{Available: output.Disk.Available, Total: output.Disk.Total, Used: output.Disk.Used, Free: output.Disk.Free, Message: output.Disk.Message},
		Network:      v1.NetworkInfo{Available: output.Network.Available, ReceivedBytes: output.Network.ReceivedBytes, SentBytes: output.Network.SentBytes, Message: output.Network.Message},
		Host:         v1.HostInfo{Available: output.Host.Available, CpuPercent: output.Host.CpuPercent, MemoryTotal: output.Host.MemoryTotal, MemoryUsed: output.Host.MemoryUsed, MemoryPercent: output.Host.MemoryPercent, DiskTotal: output.Host.DiskTotal, DiskUsed: output.Host.DiskUsed, DiskFree: output.Host.DiskFree, DiskPercent: output.Host.DiskPercent, NetworkReceivedBytes: output.Host.NetworkReceivedBytes, NetworkSentBytes: output.Host.NetworkSentBytes, Uptime: output.Host.Uptime, Message: output.Host.Message},
		Process:      v1.ProcessInfo{Available: output.Process.Available, CpuPercent: output.Process.CpuPercent, MemoryBytes: output.Process.MemoryBytes, HeapAlloc: output.Process.HeapAlloc, HeapSys: output.Process.HeapSys, Goroutines: output.Process.Goroutines, NumGC: output.Process.NumGC, Uptime: output.Process.Uptime, Message: output.Process.Message},
		Database:     v1.DatabaseInfo{Available: output.Database.Available, OpenConnections: output.Database.OpenConnections, InUse: output.Database.InUse, Idle: output.Database.Idle, WaitCount: output.Database.WaitCount, WaitDurationMs: output.Database.WaitDurationMs, MaxOpen: output.Database.MaxOpen, Message: output.Database.Message},
		Redis:        v1.RedisInfo{Available: output.Redis.Available, LatencyMs: output.Redis.LatencyMs, Message: output.Redis.Message},
		SlowRequests: v1.SlowRequestInfo{Available: output.SlowRequests.Available, ThresholdMs: output.SlowRequests.ThresholdMs, Count: output.SlowRequests.Count, Items: slowItems, Message: output.SlowRequests.Message},
	}
}

func mapCronLogListInput(req *v1.CronLogListReq) *model.CronLogListInput {
	return &model.CronLogListInput{TaskId: req.TaskId, Page: req.Page, PageSize: req.PageSize, Status: req.Status, TaskName: req.TaskName, InvokeTarget: req.InvokeTarget}
}

func mapCronLogItem(item model.CronLogItem) v1.CronLogItem {
	return v1.CronLogItem{TaskId: item.TaskId, TriggerKind: item.TriggerKind, CreatedAt: item.CreatedAt, Id: item.Id, TenantId: item.TenantId, TaskName: item.TaskName, InvokeTarget: item.InvokeTarget, Status: item.Status, Error: item.Error, Duration: item.Duration, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt, RetryOf: item.RetryOf}
}

func mapCronLogListOutput(output *model.CronLogListOutput) *v1.CronLogListRes {
	items := make([]v1.CronLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapCronLogItem(item))
	}
	return &v1.CronLogListRes{Items: items, Total: output.Total}
}

func mapSystemMigrationListInput(req *v1.SystemMigrationListReq) *model.SystemMigrationListInput {
	return &model.SystemMigrationListInput{Page: req.Page, PageSize: req.PageSize, Status: req.Status, TenantId: req.TenantId}
}

func mapSystemMigrationListOutput(output *model.SystemMigrationListOutput) *v1.SystemMigrationListRes {
	items := make([]v1.SystemMigrationItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.SystemMigrationItem{TenantId: item.TenantId, SchemaName: item.SchemaName, Version: item.Version, Status: item.Status, Error: item.Error, AppliedAt: item.AppliedAt, UpdatedAt: item.UpdatedAt})
	}
	return &v1.SystemMigrationListRes{Items: items, Total: output.Total}
}

func mapSystemStorageOutput(output *model.SystemStorageOutput) *v1.SystemStorageRes {
	return &v1.SystemStorageRes{Driver: output.Driver, FileCount: output.FileCount, TotalSize: output.TotalSize}
}
