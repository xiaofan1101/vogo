package apisweep

import (
	"time"

	"vogo/internal/consts"
)

// Server中心（加密主密钥）和Server中心 → Server诊断（Server 实例）的用例。

const (
	// opsHeapProfile 是采集用的剖析类型：堆内存是快照，不用等采集时长。
	opsHeapProfile = "heap"
	// opsRewrapRetireGap 是换主密钥和启动重新加密之间等的时间：两者都按秒记，重新加密的开始时间不能早于退役时间。
	opsRewrapRetireGap = time.Second
	// opsRewrapTimeout 是等一次重新加密结束的最长时间：刚换过主密钥时它先等满 30 秒才开始扫描。
	opsRewrapTimeout = 90 * time.Second
)

// opsEncryptionStatus 读加密主密钥状态（当前、历史主密钥，最近一次重新加密）。
func opsEncryptionStatus(c *caseCtx) map[string]any {
	return opsData(opsPlatform(c, "GET /admin/server-center/encryption/status", nil, nil))
}

// 保留当前的缓存和复用设置。独立保存用例沿用当前密钥，历史删除用例使用新生成的密钥。
func opsEncryptionBody(status, key map[string]any) map[string]any {
	body := map[string]any{"mode": "local", "password": sweepPassword, "fingerprint": key["fingerprint"]}
	for _, name := range []string{"reuseSeconds", "maxUses", "cacheInitialSeconds", "cacheExtendSeconds", "cacheMaxAgeSeconds", "cacheMaxEntries"} {
		body[name] = status[name]
	}
	return body
}

// opsHistoryRemove 删的是巡检自己换下来的历史主密钥：生成一把新的本地主密钥并保存为当前主密钥，原来那把进历史；
// 再跑一次重新加密并等它结束（历史主密钥下没有信封、重新加密晚于退役时才能删）。
func opsHistoryRemove(c *caseCtx, req *request) {
	req.body = map[string]any{"ref": opsRetireMasterKey(c), "password": sweepPassword}
}

// opsRetireMasterKey 换主密钥并重新加密，返回退下来的那把主密钥的 ref；中途失败时返回已知的 ref，本接口照常调用。
func opsRetireMasterKey(c *caseCtx) string {
	before := opsEncryptionStatus(c)
	current, _ := before["current"].(map[string]any)
	ref := opsText(current["ref"])
	key := opsData(opsPlatform(c, "POST /admin/server-center/encryption/local-key", nil, map[string]any{}))
	body := opsEncryptionBody(before, key)
	if opsPlatform(c, "POST /admin/server-center/encryption/update", nil, body).Code != consts.CodeSuccess {
		return ref
	}
	time.Sleep(opsRewrapRetireGap)
	// 写阶段已经启动过一次重新加密，还没跑完时启动会被拒绝（同时只跑一个），等它结束再启动。
	started := opsWaitFor(opsRewrapTimeout, func() bool {
		return opsPlatform(c, "POST /admin/server-center/encryption/rewrap", nil, map[string]any{}).Code == consts.CodeSuccess
	})
	if started {
		opsWaitFor(opsRewrapTimeout, func() bool {
			rewrap, _ := opsEncryptionStatus(c)["rewrap"].(map[string]any)
			return rewrap["state"] != nil && rewrap["state"] != "running"
		})
	}
	return ref
}

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/server-center/encryption/update": func(c *caseCtx, req *request) {
			status := opsEncryptionStatus(c)
			req.body = opsEncryptionBody(status, dataMap(status["current"]))
		},
		// Server 实例的性能剖析：采集本进程（租约有效的 Server 节点）的堆内存快照，等采集完成后解析、下载。
		"POST /admin/profiling/collect": func(c *caseCtx, req *request) {
			req.body = map[string]any{"targetId": opsServerTarget(c), "profileTypes": []any{opsHeapProfile}}
		},
		"GET /admin/profiling/analysis": func(c *caseCtx, req *request) {
			req.query["id"] = opsServerProfile(c)
			req.query["profileType"] = opsHeapProfile
		},
		"GET /admin/profiling/download": func(c *caseCtx, req *request) {
			req.query["id"] = opsServerProfile(c)
		},
	})
}

// opsServerTarget 返回第一个在线的 Server 实例编号；没有时返回空字符串（巡检进程没有领 Server 节点租约时就没有）。
func opsServerTarget(c *caseCtx) string {
	for _, item := range opsItems(opsPlatform(c, "GET /admin/profiling/targets", nil, nil)) {
		if item["online"] == true {
			return opsText(item["id"])
		}
	}
	return ""
}

// opsServerProfile 采集一次 Server 堆内存快照并等它结束，返回采集编号；同一轮里解析和下载共用这一份。
func opsServerProfile(c *caseCtx) string {
	st := opsStateOf(c)
	if st.profile != "" {
		return st.profile
	}
	target := opsServerTarget(c)
	if target == "" {
		return ""
	}
	res := opsPlatform(c, "POST /admin/profiling/collect", nil, map[string]any{"targetId": target, "profileTypes": []any{opsHeapProfile}})
	st.profile = opsText(opsData(res)["id"])
	if st.profile == "" {
		return ""
	}
	opsWait(func() bool {
		for _, item := range opsItems(opsPlatform(c, "GET /admin/profiling/list", nil, nil)) {
			if opsText(item["id"]) == st.profile {
				return item["status"] == "done" || item["status"] == "failed"
			}
		}
		return false
	})
	return st.profile
}
