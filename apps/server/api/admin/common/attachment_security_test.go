package common

import (
	"reflect"
	"testing"
)

func TestAttachmentListItemDoesNotExposeStorageLocator(t *testing.T) {
	typeOfItem := reflect.TypeOf(AttachmentItem{})
	for _, forbidden := range []string{"Url", "Path"} {
		if _, exposed := typeOfItem.FieldByName(forbidden); exposed {
			t.Fatalf("attachment list exposes internal storage field %s", forbidden)
		}
	}
}
