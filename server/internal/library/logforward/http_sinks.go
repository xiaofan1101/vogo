package logforward

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// responseLimit 是读取目标响应的最大字节数：只用来判断成功和取出错原因。
const responseLimit = 64 * 1024

// post 发送一次请求，2xx 以外算失败；返回响应内容供各类型再判断。
func post(ctx context.Context, client *http.Client, url, contentType string, body []byte, header func(http.Header)) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", contentType)
	if header != nil {
		header(request.Header)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	content, _ := io.ReadAll(io.LimitReader(response.Body, responseLimit))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return content, gerror.Newf("HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(content)))
	}
	return content, nil
}

// elasticsearchSender 用批量写入接口（_bulk）写 Elasticsearch/OpenSearch；文档编号就是日志编号，重发覆盖同一文档。
type elasticsearchSender struct {
	config Config
	client *http.Client
}

func (s *elasticsearchSender) Send(ctx context.Context, events []Event) error {
	var body bytes.Buffer
	for _, event := range events {
		action, err := json.Marshal(map[string]any{"index": map[string]any{"_index": s.indexFor(event), "_id": event.ID}})
		if err != nil {
			return err
		}
		document, err := event.JSON()
		if err != nil {
			return err
		}
		body.Write(action)
		body.WriteByte('\n')
		body.Write(document)
		body.WriteByte('\n')
	}
	content, err := post(ctx, s.client, strings.TrimRight(s.config.Settings.URL, "/")+"/_bulk", "application/x-ndjson", body.Bytes(), s.authorize)
	if err != nil {
		return err
	}
	return bulkItemError(content)
}

// indexFor 展开索引名里的日期：按日志时间（UTC），与 Elasticsearch 的日期习惯一致。
func (s *elasticsearchSender) indexFor(event Event) string {
	return strings.ReplaceAll(s.config.Settings.Index, "{yyyy.MM.dd}", event.Time.UTC().Format("2006.01.02"))
}

func (s *elasticsearchSender) authorize(header http.Header) {
	switch s.config.Settings.AuthMode {
	case "apikey":
		header.Set("Authorization", "ApiKey "+s.config.Secret)
	case "basic":
		request := http.Request{Header: header}
		request.SetBasicAuth(s.config.Settings.Username, s.config.Secret)
	}
}

// bulkItemError 在批量写入有条目失败时返回第一条的原因：整批按失败处理，重发时文档编号相同，不会重复。
func bulkItemError(content []byte) error {
	var result struct {
		Errors bool `json:"errors"`
		Items  []map[string]struct {
			Error any `json:"error"`
		} `json:"items"`
	}
	if err := json.Unmarshal(content, &result); err != nil {
		return gerror.Wrap(err, "unexpected bulk response")
	}
	if !result.Errors {
		return nil
	}
	for _, item := range result.Items {
		for _, outcome := range item {
			if outcome.Error != nil {
				detail, _ := json.Marshal(outcome.Error)
				return gerror.Newf("bulk item failed: %s", detail)
			}
		}
	}
	return gerror.New("bulk request reported errors")
}

func (s *elasticsearchSender) Close() error { return closeIdle(s.client) }

// splunkSender 走 Splunk 的 HTTP 事件收集接口（HEC）：一批日志拼成连续的事件对象，一次发出。
type splunkSender struct {
	config Config
	client *http.Client
}

func (s *splunkSender) Send(ctx context.Context, events []Event) error {
	var body bytes.Buffer
	for _, event := range events {
		item := map[string]any{"time": event.Time.Unix(), "source": "vogo", "event": event.Document()}
		if s.config.Settings.Index != "" {
			item["index"] = s.config.Settings.Index
		}
		if s.config.Settings.SourceType != "" {
			item["sourcetype"] = s.config.Settings.SourceType
		}
		encoded, err := json.Marshal(item)
		if err != nil {
			return err
		}
		body.Write(encoded)
	}
	content, err := post(ctx, s.client, s.config.Settings.URL, "application/json", body.Bytes(), func(header http.Header) {
		header.Set("Authorization", "Splunk "+s.config.Secret)
	})
	if err != nil {
		return err
	}
	var result struct {
		Text string `json:"text"`
		Code int    `json:"code"`
	}
	if json.Unmarshal(content, &result) == nil && result.Code != 0 {
		return gerror.Newf("HEC code %d: %s", result.Code, result.Text)
	}
	return nil
}

func (s *splunkSender) Close() error { return closeIdle(s.client) }

// httpSender 把一批日志按每行一条 JSON（NDJSON）POST 到接收地址。
type httpSender struct {
	config Config
	client *http.Client
}

func (s *httpSender) Send(ctx context.Context, events []Event) error {
	var body bytes.Buffer
	for _, event := range events {
		encoded, err := event.JSON()
		if err != nil {
			return err
		}
		body.Write(encoded)
		body.WriteByte('\n')
	}
	_, err := post(ctx, s.client, s.config.Settings.URL, "application/x-ndjson", body.Bytes(), func(header http.Header) {
		if s.config.Settings.HeaderName != "" {
			header.Set(s.config.Settings.HeaderName, s.config.Secret)
		}
	})
	return err
}

func (s *httpSender) Close() error { return closeIdle(s.client) }
