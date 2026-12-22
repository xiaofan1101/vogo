package datadir

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestProtectCreatesADirectoryOnlyTheAgentCanUse(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vogo", "agent")
	for range 2 { // 第二次相当于重启：目录已经存在，应当照常通过。
		if err := Protect(root); err != nil {
			t.Fatal(err)
		}
	}
	key := filepath.Join(root, "task", "credentials", "client.key")
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	user, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, key} {
		found, err := readAccess(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = checkRoot(found, user); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestProtectRefusesAnExistingDirectoryOthersCanRead(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vogo", "agent")
	if err := Protect(root); err != nil {
		t.Fatal(err)
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;OW)(A;OICI;FR;;;BU)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if err = Protect(root); err == nil {
		t.Fatal("a data directory readable by ordinary users was accepted")
	}
}

func TestProtectRefusesARedirectedDirectory(t *testing.T) {
	base := t.TempDir()
	target, root := filepath.Join(base, "elsewhere"), filepath.Join(base, "vogo", "agent")
	if err := Protect(target); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", root, target).CombinedOutput(); err != nil {
		t.Fatalf("create junction: %v: %s", err, output)
	}
	if err := Protect(root); err == nil {
		t.Fatal("a junction was accepted as the data directory")
	}
}
