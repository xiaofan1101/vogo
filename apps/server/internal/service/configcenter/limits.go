package configcenter

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
)

// 配置中心的字节上限。配置项列表、发布快照、差异比较、导出和客户端读取都会把命名空间的数据读入内存并复制多份
// （扫描、JSON 编解码、合并），只限条数时单个字段可以大到请求体上限，几十次写入就能让一次读取占用数 GB 内存。
// 这里给每个可写字段和每个命名空间都设上限，让任何一次整份读取的规模都可预期。
const (
	// configItemValueMaxBytes：单个配置值（明文）的字节数。properties 的单项配置通常不足 1 KiB；json、yaml、text
	// 命名空间把整份文件存为一个 content 项，64 KiB 约合 1500 行配置文件，比 Apollo 默认的 20000 字符宽松。
	// 更大的内容应放到对象存储，而不是放进每次变更都整份下发给全部客户端的配置。
	configItemValueMaxBytes = 64 << 10
	// configItemRemarkMaxChars：配置项备注的字符数。备注是给人看的一句说明，按字符计与前端输入框一致，UTF-8 下最多 2000 字节。
	configItemRemarkMaxChars = 500
	// configNamespaceMaxBytes：一个命名空间全部未删除配置项（含停用项）的键、存储值和备注的字节总数；加密配置按密文计，
	// 发布快照里存的就是密文。8 MiB 是常见命名空间（几 KiB 到几百 KiB）的数十倍；发布时快照约复制 4 份，
	// 客户端读取时本地和共享命名空间各解码一份，单次操作的内存因此控制在几十 MiB。
	configNamespaceMaxBytes = 8 << 20
	// configGrayRuleMaxBytes：规范化后灰度规则 JSON 的字节数。灰度规则随每条发布记录返回，发布记录列表每页最多 200 条；
	// 4 KiB 约容纳 250 个 IPv4 地址或几十组标签，足够圈定灰度实例，一页记录的灰度规则合计不超过 1 MiB。
	configGrayRuleMaxBytes = 4 << 10
	// configReleaseCommentMaxChars：发布说明、回滚说明和审批意见的字符数，UTF-8 下最多 4000 字节；发布记录列表逐行返回这些说明。
	configReleaseCommentMaxChars = 1000
	// configReleaseTitleMaxChars：发布标题的字符数，与 config_release.title 的 varchar(128) 一致，超长时给出明确提示而不是数据库报错。
	configReleaseTitleMaxChars = 128
)

// configItemStoredBytesSQL 是一个配置项计入命名空间字节总数的部分：键、存储值（加密配置为密文）和备注。
const configItemStoredBytesSQL = "octet_length(key)+octet_length(value)+octet_length(remark)"

// validateConfigItemValueSize 按 UTF-8 字节检查单个配置值；导入、保存和回收站恢复都经过这里。
func validateConfigItemValueSize(value string) error {
	if len(value) > configItemValueMaxBytes {
		return configCenterError("config_center.item_value_too_large", i18n.Params{"max": configItemValueMaxBytes >> 10, "size": len(value)})
	}
	return nil
}

// validateConfigCenterTextLength 按字符数检查备注、标题和说明这类给人看的文本；key 是超长时的提示编码，
// 与接口校验标签共用，文案里的上限须与 maxChars 一致。
func validateConfigCenterTextLength(key, value string, maxChars int) error {
	if utf8.RuneCountInString(value) > maxChars {
		return configCenterError(key)
	}
	return nil
}

// validateConfigCenterReleaseText 检查发布、回滚的标题和说明。
func validateConfigCenterReleaseText(title, comment string) error {
	if err := validateConfigCenterTextLength("config_center.release_title_too_long", title, configReleaseTitleMaxChars); err != nil {
		return err
	}
	return validateConfigCenterTextLength("config_center.release_comment_too_long", comment, configReleaseCommentMaxChars)
}

// ensureNamespaceItemBytesTx 检查命名空间未删除配置项的字节总数加上 extra 后不超过上限。调用方须已在同一事务里锁定该命名空间，
// 统计和写入才不会与其他写入交错；写入之后调用时 extra 为 0，统计结果已包含本次写入，修改、覆盖和新增都按写入后的实际大小判断。
func ensureNamespaceItemBytesTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64, extra int64) error {
	value, err := tx.Model(dao.ConfigItem.Table()).Ctx(ctx).Where(do.ConfigItem{TenantId: tenantID, NamespaceId: namespaceID}).
		Where("deleted_at IS NULL").Fields("COALESCE(SUM(" + configItemStoredBytesSQL + "),0)").Value()
	if err != nil {
		return err
	}
	if total := value.Int64() + extra; total > configNamespaceMaxBytes {
		return configCenterError("config_center.namespace_bytes_exceeded", i18n.Params{
			"max": configNamespaceMaxBytes >> 20, "size": fmt.Sprintf("%.2f", float64(total)/(1<<20)),
		})
	}
	return nil
}

// deletedConfigItemBytesTx 返回回收站中配置项计入命名空间字节总数的大小。
func deletedConfigItemBytesTx(ctx context.Context, tx gdb.TX, tenantID string, itemID int64) (int64, error) {
	value, err := dao.ConfigItem.Ctx(ctx).TX(tx).Unscoped().Where(do.ConfigItem{TenantId: tenantID, Id: itemID}).Fields(configItemStoredBytesSQL).Value()
	if err != nil {
		return 0, err
	}
	return value.Int64(), nil
}
