package system

import "testing"

func TestCmsSiteViewIsRegisteredReadAction(t *testing.T) {
	if !isRegisteredReadAction("cms:site:view") {
		t.Fatal("cms:site:view must be a registered read action")
	}
	if isRegisteredReadAction("cms:site:edit") {
		t.Fatal("cms:site:edit must not be treated as a read action")
	}
}
