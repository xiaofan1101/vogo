// Package datadir 保护 Agent 的数据目录。里面有客户端私钥和令牌，同一台机器上的其他普通用户读到就能冒充这个 Agent。
//
// Linux 和 macOS 上靠创建文件时的 0700、0600 权限就够了。Windows 不按这些权限限制读取，新目录继承上级的权限，
// 而 C:\ProgramData 默认允许普通用户读，所以要单独设置访问权限，并在每次启动时检查。
package datadir

import (
	"fmt"
	"slices"
)

// 各种 Windows 上都固定的账号编号（SID）。
const (
	systemSID         = "S-1-5-18"
	administratorsSID = "S-1-5-32-544"
	// 下面两个不是真实账号，指「创建文件的人」和「文件的所有者」。能在数据目录里建文件的只有受信任的账号。
	creatorOwnerSID = "S-1-3-0"
	ownerRightsSID  = "S-1-3-4"
)

// 拿到其中任何一项，就能把上级目录里的数据目录换成自己的。
const (
	deleteChild = 0x00000040
	deleteSelf  = 0x00010000
	writeDAC    = 0x00040000
	writeOwner  = 0x00080000
	genericAll  = 0x10000000

	replaceChildren = deleteChild | deleteSelf | writeDAC | writeOwner | genericAll
	anyAccess       = ^uint32(0)
)

// access 是一个目录的所有者和全部允许项。拒绝项只会收紧权限，不用记录。
type access struct {
	owner  string
	grants []grant
}

type grant struct {
	sid  string
	mask uint32
	// inheritOnly 表示只对以后在里面新建的文件生效，对目录本身不生效。
	inheritOnly bool
}

// privateDescriptor 是新建数据目录用的权限：不继承上级，只允许 SYSTEM、管理员和运行 Agent 的账号访问，对里面的文件同样生效。
func privateDescriptor(agentSID string) string {
	return "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + agentSID + ")"
}

// checkRoot 检查数据目录：所有者和能访问它的都只能是受信任的账号。
func checkRoot(directory access, agentSID string) error {
	return directory.check(agentSID, anyAccess)
}

// checkParent 检查数据目录的上级。其他产品和用户可以读它，但不能有权把数据目录整个换掉。
func checkParent(directory access, agentSID string) error {
	current := access{owner: directory.owner}
	for _, item := range directory.grants {
		if !item.inheritOnly {
			current.grants = append(current.grants, item)
		}
	}
	return current.check(agentSID, replaceChildren)
}

func (a access) check(agentSID string, forbidden uint32) error {
	accounts := []string{systemSID, administratorsSID, agentSID}
	if !slices.Contains(accounts, a.owner) {
		return fmt.Errorf("it is owned by %s; the owner must be SYSTEM, Administrators or the account running the Agent", a.owner)
	}
	accounts = append(accounts, creatorOwnerSID, ownerRightsSID)
	for _, item := range a.grants {
		if item.mask&forbidden != 0 && !slices.Contains(accounts, item.sid) {
			return fmt.Errorf("it grants access %#x to %s; only SYSTEM, Administrators and the account running the Agent may have it", item.mask, item.sid)
		}
	}
	return nil
}
