package devtool

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// textEntry 是翻译表里的一条：编码和文案。
type textEntry struct {
	key  string
	text string
}

// mergeGeneratedTexts 把一张表生成的字段提示合并进模块的翻译表文件（不存在时新建）：先删掉以 prefix 开头的旧编码
// （这张表以前生成的，字段可能已经改了），其余编码和顺序原样保留，新编码按字典序插到第一个比它大的编码前面；
// 写法与现有翻译表一致（两格缩进、不转义 HTML 字符、末尾换行）。文件不存在且没有要登记的文案时返回 nil，不建空文件。
func mergeGeneratedTexts(path, prefix string, texts map[string]string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if os.IsNotExist(err) && len(texts) == 0 {
		return nil, nil
	}
	existing, err := readTextEntries(raw)
	if err != nil {
		return nil, gerror.Wrapf(err, "读取翻译表 %s 失败", path)
	}
	return encodeTextEntries(mergeTextEntries(existing, prefix, texts))
}

// mergeTextEntries 去掉 prefix 下的旧编码，按字典序插入新编码，其余编码保持原来的顺序。
func mergeTextEntries(existing []textEntry, prefix string, texts map[string]string) []textEntry {
	added := make([]textEntry, 0, len(texts))
	for key, text := range texts {
		added = append(added, textEntry{key: key, text: text})
	}
	sort.Slice(added, func(i, j int) bool { return added[i].key < added[j].key })

	merged := make([]textEntry, 0, len(existing)+len(added))
	for _, entry := range existing {
		if strings.HasPrefix(entry.key, prefix) {
			continue
		}
		for len(added) > 0 && added[0].key < entry.key {
			merged = append(merged, added[0])
			added = added[1:]
		}
		merged = append(merged, entry)
	}
	return append(merged, added...)
}

// readTextEntries 按文件里的顺序读出「编码 → 文案」对象；空文件当作没有编码。
func readTextEntries(raw []byte) ([]textEntry, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, gerror.New("不是 JSON 对象")
	}
	var entries []textEntry
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		var text string
		if err := decoder.Decode(&text); err != nil {
			return nil, gerror.Wrapf(err, "编码 %s 的文案不是字符串", key)
		}
		entries = append(entries, textEntry{key: key, text: text})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return entries, nil
}

// encodeTextEntries 按给定顺序写出翻译表。
func encodeTextEntries(entries []textEntry) ([]byte, error) {
	if len(entries) == 0 {
		return []byte("{}\n"), nil
	}
	var out bytes.Buffer
	out.WriteString("{\n")
	for index, entry := range entries {
		key, err := encodeJSONString(entry.key)
		if err != nil {
			return nil, err
		}
		text, err := encodeJSONString(entry.text)
		if err != nil {
			return nil, err
		}
		out.WriteString("  " + key + ": " + text)
		if index < len(entries)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("}\n")
	return out.Bytes(), nil
}

func encodeJSONString(value string) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}
