package datadir

import (
	"strings"
	"testing"
)

const (
	agentAccount = "S-1-5-21-1-2-3-1001"
	otherAccount = "S-1-5-21-1-2-3-1002"
	usersGroup   = "S-1-5-32-545"
	everyone     = "S-1-1-0"

	readAndExecute = 0x1200a9
	fullControl    = 0x1f01ff
	// createEntries 是 C:\ProgramData 默认给普通用户的权限：能在子目录里新建文件和目录，不能删改别人的。
	createEntries = 0x116
)

func privateAccess() access {
	return access{owner: administratorsSID, grants: []grant{
		{sid: systemSID, mask: fullControl}, {sid: administratorsSID, mask: fullControl}, {sid: agentAccount, mask: fullControl},
	}}
}

func TestDataDirectoryIsAcceptedOnlyWhenNobodyElseCanUseIt(t *testing.T) {
	if err := checkRoot(privateAccess(), agentAccount); err != nil {
		t.Fatalf("a private directory was refused: %v", err)
	}
	for name, change := range map[string]func(*access){
		"readable by ordinary users": func(a *access) { a.grants = append(a.grants, grant{sid: usersGroup, mask: readAndExecute}) },
		"readable by everyone":       func(a *access) { a.grants = append(a.grants, grant{sid: everyone, mask: 1}) },
		"new files readable by users": func(a *access) {
			a.grants = append(a.grants, grant{sid: usersGroup, mask: readAndExecute, inheritOnly: true})
		},
		"granted to another account":       func(a *access) { a.grants = append(a.grants, grant{sid: otherAccount, mask: fullControl}) },
		"created beforehand by an account": func(a *access) { a.owner = otherAccount },
	} {
		t.Run(name, func(t *testing.T) {
			directory := privateAccess()
			change(&directory)
			err := checkRoot(directory, agentAccount)
			if err == nil {
				t.Fatal("the Agent would store its private key where another account can reach it")
			}
			if !strings.Contains(err.Error(), "S-1-") {
				t.Fatalf("the operator cannot tell which account to fix: %v", err)
			}
		})
	}
}

func TestParentIsAcceptedUnlessAnotherAccountCanReplaceTheDataDirectory(t *testing.T) {
	inherited := access{owner: administratorsSID, grants: []grant{
		{sid: systemSID, mask: fullControl}, {sid: administratorsSID, mask: fullControl},
		{sid: "S-1-3-0", mask: genericAll, inheritOnly: true},
		{sid: usersGroup, mask: readAndExecute}, {sid: usersGroup, mask: createEntries},
	}}
	if err := checkParent(inherited, agentAccount); err != nil {
		t.Fatalf("the default permissions below C:\\ProgramData were refused: %v", err)
	}
	for name, mask := range map[string]uint32{
		"delete children": deleteChild, "delete": deleteSelf, "change permissions": writeDAC, "take ownership": writeOwner, "full control": genericAll,
	} {
		t.Run(name, func(t *testing.T) {
			directory := inherited
			directory.grants = append([]grant{{sid: usersGroup, mask: mask}}, inherited.grants...)
			if err := checkParent(directory, agentAccount); err == nil {
				t.Fatal("another account can swap the data directory for its own")
			}
		})
	}
	inherited.owner = otherAccount
	if err := checkParent(inherited, agentAccount); err == nil {
		t.Fatal("the owner of the parent can always change its permissions")
	}
}

func TestPrivateDescriptorBlocksInheritedPermissions(t *testing.T) {
	want := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + agentAccount + ")"
	if got := privateDescriptor(agentAccount); got != want {
		t.Fatalf("descriptor=%q want=%q", got, want)
	}
}
