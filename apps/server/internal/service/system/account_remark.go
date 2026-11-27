package system

import (
	"fmt"
	"unicode/utf8"

	"vogo/internal/inputerror"
)

// AccountRemarkMaxRunes 是后台账号和会员备注的上限，与接口的 max-length 一致。备注列是 text，CSV 导入直接调用服务层，
// 不经过接口校验，所以服务层同样检查：否则导入的超长备注会让之后的编辑表单原样提交时被接口拒绝。
const AccountRemarkMaxRunes = 500

// ValidateAccountRemark 检查后台账号或会员备注的长度。
func ValidateAccountRemark(remark string) error {
	if utf8.RuneCountInString(remark) > AccountRemarkMaxRunes {
		return inputerror.Invalid(fmt.Sprintf("备注不能超过%d个字符", AccountRemarkMaxRunes))
	}
	return nil
}
