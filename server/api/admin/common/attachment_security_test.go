package common_test

import (
	"reflect"
	"testing"

	attachmentv1 "vogo/api/admin/common/attachment/v1"
)

func TestAttachmentListItemDoesNotExposeStorageLocator(t *testing.T) {
	typeOfItem := reflect.TypeOf(attachmentv1.Item{})
	for _, forbidden := range []string{"Url", "Path"} {
		if _, exposed := typeOfItem.FieldByName(forbidden); exposed {
			t.Fatalf("attachment list exposes internal storage field %s", forbidden)
		}
	}
}
