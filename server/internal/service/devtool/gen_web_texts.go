package devtool

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// jsonMember 是前端语言包里的一项。值是对象时按文件里的顺序展开成下一层；其余值（文字等）保留文件里的原样内容，
// 写回时不改转义和写法。
type jsonMember struct {
	key      string
	raw      json.RawMessage
	members  []jsonMember
	isObject bool
}

// generatorWebLocaleRoot 是前端应用的语言包目录，生成的页面在这里登记表名和字段名的中英文文字。
func generatorWebLocaleRoot(serverRoot string) string {
	return filepath.Join(serverRoot, "..", "web", "apps", "web-antd-vogo", "src", "locales", "langs")
}

// mergeGeneratedWebTexts 把一张表的页面文字合并进模块的前端语言包（不存在时新建）：先删掉 prefix（generated.<表>）下
// 以前生成的整组文字（字段可能已经改了），其余键和顺序原样保留，新键按字典序插到同一层第一个比它大的键前面；写法与现有
// 语言包一致（两格缩进、对象逐键换行、不转义 HTML 字符、末尾换行）。texts 的键是语言包里用点分隔的位置。
// 文件不存在且没有要登记的文字时返回 nil，不建空文件。
func mergeGeneratedWebTexts(path, prefix string, texts map[string]string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if os.IsNotExist(err) && len(texts) == 0 {
		return nil, nil
	}
	members, err := readJSONMembers(raw)
	if err != nil {
		return nil, gerror.Wrapf(err, "读取前端语言包 %s 失败", path)
	}
	members = removeJSONMember(members, strings.Split(prefix, "."))
	keys := make([]string, 0, len(texts))
	for key := range texts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		text, err := encodeJSONString(texts[key])
		if err != nil {
			return nil, err
		}
		if members, err = insertJSONMember(members, strings.Split(key, "."), json.RawMessage(text)); err != nil {
			return nil, gerror.Wrapf(err, "前端语言包 %s 登记 %s 失败", path, key)
		}
	}
	return encodeJSONMembers(members), nil
}

// removeJSONMember 删掉 path 处的一项；删完变空的上层对象一并删掉，避免留下空对象。
func removeJSONMember(members []jsonMember, path []string) []jsonMember {
	result := make([]jsonMember, 0, len(members))
	for _, member := range members {
		switch {
		case member.key != path[0]:
			result = append(result, member)
		case len(path) == 1:
			// 要删的就是这一项。
		case !member.isObject:
			// 不是对象，下面没有要删的；登记时报错，不覆盖。
			result = append(result, member)
		default:
			if children := removeJSONMember(member.members, path[1:]); len(children) > 0 {
				result = append(result, jsonMember{key: member.key, members: children, isObject: true})
			}
		}
	}
	return result
}

// insertJSONMember 在 path 处登记一项文字，缺少的上层对象按字典序插入；途中遇到的同名键不是对象、或位置上已有值时报错。
func insertJSONMember(members []jsonMember, path []string, value json.RawMessage) ([]jsonMember, error) {
	for index, member := range members {
		if member.key != path[0] {
			continue
		}
		if len(path) == 1 || !member.isObject {
			return nil, gerror.Newf("键 %s 已有值", path[0])
		}
		children, err := insertJSONMember(member.members, path[1:], value)
		if err != nil {
			return nil, err
		}
		result := append([]jsonMember{}, members...)
		result[index] = jsonMember{key: member.key, members: children, isObject: true}
		return result, nil
	}
	added := jsonMember{key: path[0], raw: value}
	if len(path) > 1 {
		children, err := insertJSONMember(nil, path[1:], value)
		if err != nil {
			return nil, err
		}
		added = jsonMember{key: path[0], members: children, isObject: true}
	}
	position := len(members)
	for index, member := range members {
		if member.key > added.key {
			position = index
			break
		}
	}
	result := make([]jsonMember, 0, len(members)+1)
	result = append(result, members[:position]...)
	result = append(result, added)
	return append(result, members[position:]...), nil
}

// readJSONMembers 按文件里的顺序读出语言包；空文件当作没有键。
func readJSONMembers(raw []byte) ([]jsonMember, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, gerror.New("不是 JSON 对象")
	}
	var members []jsonMember
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, gerror.Wrapf(err, "键 %s 的值无效", key)
		}
		member := jsonMember{key: key, raw: value}
		if bytes.HasPrefix(bytes.TrimSpace(value), []byte("{")) {
			children, err := readJSONMembers(value)
			if err != nil {
				return nil, gerror.Wrapf(err, "键 %s", key)
			}
			member = jsonMember{key: key, members: children, isObject: true}
		}
		members = append(members, member)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return members, nil
}

// encodeJSONMembers 按给定顺序写出语言包。
func encodeJSONMembers(members []jsonMember) []byte {
	var out bytes.Buffer
	writeJSONObject(&out, members, "")
	out.WriteString("\n")
	return out.Bytes()
}

func writeJSONObject(out *bytes.Buffer, members []jsonMember, indent string) {
	if len(members) == 0 {
		out.WriteString("{}")
		return
	}
	out.WriteString("{\n")
	for index, member := range members {
		key, _ := encodeJSONString(member.key) // 编码字符串不会失败
		out.WriteString(indent + "  " + key + ": ")
		if member.isObject {
			writeJSONObject(out, member.members, indent+"  ")
		} else {
			out.Write(member.raw)
		}
		if index < len(members)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString(indent + "}")
}
