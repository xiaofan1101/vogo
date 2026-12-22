package datadir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Protect 准备好数据目录 root：没有时建成只有 SYSTEM、管理员和当前账号能访问的；已有的检查权限，过宽就返回错误，不自动改。
// 要在往里写任何文件之前调用。
func Protect(root string) error {
	account, err := currentUserSID()
	if err != nil {
		return err
	}
	parent := filepath.Dir(root)
	if err = os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create the parent of the Agent data directory: %w", err)
	}
	if err = createPrivate(root, account); err != nil {
		return err
	}
	// 建好之后再查上级：里面有了数据目录，上级就不能再被改成指向别处的链接。
	for _, directory := range []struct {
		path  string
		check func(access, string) error
	}{{parent, checkParent}, {root, checkRoot}} {
		found, err := readAccess(directory.path)
		if err != nil {
			return err
		}
		if err = directory.check(found, account); err != nil {
			return fmt.Errorf("refuse to keep Agent credentials below %s: %w", directory.path, err)
		}
	}
	return nil
}

func currentUserSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("read the account running the Agent: %w", err)
	}
	return user.User.Sid.String(), nil
}

// createPrivate 建目录时就带上权限，中间没有别人能进来的空档。已经存在时不动它。
func createPrivate(path, account string) error {
	descriptor, err := windows.SecurityDescriptorFromString(privateDescriptor(account))
	if err != nil {
		return fmt.Errorf("prepare Agent data directory permissions: %w", err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("invalid Agent data directory: %w", err)
	}
	attributes := windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	if err = windows.CreateDirectory(name, &attributes); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("create Agent data directory %s: %w", path, err)
	}
	return nil
}

// readAccess 读取 path 的所有者和允许项。path 是链接时返回错误：建链接的人随时能把它指到别处。
func readAccess(path string) (access, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return access{}, fmt.Errorf("invalid Agent data directory: %w", err)
	}
	// 类型和权限从同一个句柄读，避免两次按路径打开时中途被换掉。
	handle, err := windows.CreateFile(name, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return access{}, fmt.Errorf("open %s to check its permissions: %w", path, err)
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var information windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(handle, &information); err != nil {
		return access{}, fmt.Errorf("read attributes of %s: %w", path, err)
	}
	if information.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return access{}, fmt.Errorf("%s is a link or mount point; the Agent data directory must be a real directory", path)
	}
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return access{}, fmt.Errorf("read permissions of %s: %w", path, err)
	}
	owner, _, err := descriptor.Owner()
	if err != nil || owner == nil {
		return access{}, fmt.Errorf("%s has no readable owner: %w", path, errors.Join(err, windows.ERROR_INVALID_OWNER))
	}
	grants, err := readGrants(descriptor)
	if err != nil {
		return access{}, fmt.Errorf("read permissions of %s: %w", path, err)
	}
	return access{owner: owner.String(), grants: grants}, nil
}

func readGrants(descriptor *windows.SECURITY_DESCRIPTOR) ([]grant, error) {
	list, _, err := descriptor.DACL()
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, errors.New("no access control list, so everyone has full access")
	}
	grants := make([]grant, 0, list.AceCount)
	for index := range uint32(list.AceCount) {
		var entry *windows.ACCESS_ALLOWED_ACE
		if err = windows.GetAce(list, index, &entry); err != nil {
			return nil, err
		}
		switch entry.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			grants = append(grants, grant{
				sid: (*windows.SID)(unsafe.Pointer(&entry.SidStart)).String(), mask: uint32(entry.Mask),
				inheritOnly: entry.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0,
			})
		default:
			// 带条件的允许项看不出实际放行了谁，按不安全处理。
			return nil, fmt.Errorf("unsupported access control entry type %d", entry.Header.AceType)
		}
	}
	return grants, nil
}
