package apisweep

import (
	"crypto/sha256"
	"encoding/hex"
)

// 附件（含分片上传）和存储配置的用例：附件都是巡检自己上传的；存储配置是平台接口，只用平台管理员调。

// sysChunkFile 是分片上传的文件内容：1×1 的 PNG，一片就传完。
const sysChunkFile = "png"

// sysChunkBeginBody 是开始分片上传的请求：大小和第 0 片的 SHA-256 要与随后上传的内容一致；修改时间每次不同，
// 让每次开始都是一条新的续传记录（同一文件的再次开始会续用原来的记录）。
func sysChunkBeginBody() map[string]any {
	file := fileContent(sysChunkFile)
	sum := sha256.Sum256(file.data)
	return map[string]any{"name": file.name, "size": len(file.data), "lastModified": uniqueSeq.Add(1), "headSha256": hex.EncodeToString(sum[:])}
}

// sysBeginChunk 开始一次分片上传，返回续传记录编号。
func sysBeginChunk(c *caseCtx) any {
	res := c.call("POST /admin/attachment/chunk/begin", c.env().tenant, request{body: sysChunkBeginBody()})
	return sysData(res)["uploadId"]
}

func sysChunkUpload(uploadID any) request {
	return request{body: map[string]any{"uploadId": uploadID, "index": 0}, files: map[string]string{"file": sysChunkFile}}
}

// sysUploadAttachment 上传一个附件，返回编号；测试数据里的附件没有真实文件，下载、改名都用巡检自己上传的。
func sysUploadAttachment(c *caseCtx) any {
	res := c.call("POST /admin/attachment/upload", c.env().tenant, request{files: map[string]string{"file": sysChunkFile}})
	return sysData(res)["id"]
}

// sysDefaultStorage 返回当前默认存储配置的编号。
func sysDefaultStorage(c *caseCtx) any {
	list := c.call("GET /admin/storage-config/list", c.env().platform, request{})
	return sysFindRow(list.Data, "isDefault", "true")["id"]
}

// sysStorageMigrateCase：迁移的源配置要有文件、又不能是默认配置。新建一个本地存储配置，临时设为默认后上传一个附件
// （文件就存进了它），再把默认改回原来的，然后从它迁回原来的配置。迁移由定时任务分批执行，这里只开始。
func sysStorageMigrateCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	original := sysDefaultStorage(c)
	source := sysCreateStorage(c)
	c.call("POST /admin/storage-config/default", c.env().platform, request{body: map[string]any{"id": source}})
	sysUploadAttachment(c)
	c.call("POST /admin/storage-config/default", c.env().platform, request{body: map[string]any{"id": original}})
	req.body = map[string]any{"sourceId": source, "targetId": original}
}

// sysCreateStorage 新建一个本地存储配置（存储目录不同于默认配置），返回编号。
func sysCreateStorage(c *caseCtx) any {
	created := c.call("POST /admin/storage-config/create", c.env().platform, request{body: map[string]any{
		"name": sysUnique("接口巡检存储"), "driver": "local", "localPath": sysUnique("apisweep-storage"), "status": sysStatusEnabled}})
	return sysData(created)["id"]
}

// sysStorageStopCase：停止进行中的迁移（上一步开始的那个）。
func sysStorageStopCase(c *caseCtx, req *request) {
	sysAsPlatform(c, req)
	list := c.call("GET /admin/storage-config/migrations", c.env().platform, request{})
	if row := sysFindRow(list.Data, "status", "running"); row != nil {
		req.body = map[string]any{"id": row["id"]}
	}
}

func systemFileCases() map[string]caseFunc {
	return map[string]caseFunc{
		"GET /admin/attachment/download": func(c *caseCtx, req *request) {
			sysAsTenant(c, req)
			req.query["ids"] = []any{sysUploadAttachment(c)}
		},
		// 改名只改下载用的文件名，后缀不能改。
		"POST /admin/attachment/rename": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysUploadAttachment(c), "name": "apisweep-renamed.png"}
		},
		"GET /admin/attachment/chunk/progress": func(c *caseCtx, req *request) {
			sysAsTenant(c, req)
			req.query["uploadId"] = sysBeginChunk(c)
		},
		"POST /admin/attachment/chunk/begin": func(c *caseCtx, req *request) {
			req.body = sysChunkBeginBody()
		},
		"POST /admin/attachment/chunk/upload": func(c *caseCtx, req *request) {
			upload := sysChunkUpload(sysBeginChunk(c))
			req.body, req.files = upload.body, upload.files
		},
		// 分片收齐才能合并：先开始并传完唯一的一片。
		"POST /admin/attachment/chunk/merge": func(c *caseCtx, req *request) {
			uploadID := sysBeginChunk(c)
			c.call("POST /admin/attachment/chunk/upload", c.env().tenant, sysChunkUpload(uploadID))
			req.body = map[string]any{"uploadId": uploadID}
		},
		"POST /admin/attachment/chunk/cancel": func(c *caseCtx, req *request) {
			req.body = map[string]any{"uploadId": sysBeginChunk(c)}
		},
		// 把现在的默认配置再设为默认一次：不改变新上传写到哪里，又走完连通性测试和改默认的语句。
		"POST /admin/storage-config/default": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"id": sysDefaultStorage(c)}
		},
		// 开始迁移的响应编号会被收集成「存储配置编号」，测试连通性、删除要明确指定配置。
		"POST /admin/storage-config/test": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"id": sysDefaultStorage(c)}
		},
		// 删除只能删从未被附件使用的配置：新建一个再删。
		"POST /admin/storage-config/delete": func(c *caseCtx, req *request) {
			sysAsPlatform(c, req)
			req.body = map[string]any{"id": sysCreateStorage(c)}
		},
		"POST /admin/storage-config/migrate":         sysStorageMigrateCase,
		"POST /admin/storage-config/migrations/stop": sysStorageStopCase,
	}
}
