package monitor

import (
	"reflect"
	"testing"
)

func TestSystemStorageDoesNotExposeObsoletePublicPrefix(t *testing.T) {
	if _, exposed := reflect.TypeOf(SystemStorageRes{}).FieldByName("PublicPrefix"); exposed {
		t.Fatal("storage status must not expose the obsolete public attachment prefix")
	}
}
