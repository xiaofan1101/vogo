package service

import (
	"reflect"
	"testing"

	"vogo/internal/model"
)

func TestListCreatedRangeValidation(t *testing.T) {
	for _, test := range []struct {
		from, to string
		valid    bool
	}{
		{"", "", true},
		{"2026-09-01T00:00:00Z", "2026-09-07T00:00:00Z", true},
		{"", "2026-09-07T00:00:00Z", true},
		{"invalid", "", false},
		{"2026-09-07T00:00:00Z", "2026-09-01T00:00:00Z", false},
		{"2026-09-01T00:00:00Z", "2026-09-01T00:00:00Z", false},
	} {
		_, err := parseListCreatedRange(test.from, test.to)
		if (err == nil) != test.valid {
			t.Errorf("range %q, %q: %v", test.from, test.to, err)
		}
	}
}

func TestUserExportPreservesAdvancedFilters(t *testing.T) {
	input := map[string]any{"phone": "123", "email": "example.test", "roleId": int64(9007199254740993), "lockedState": "locked", "createdFrom": "2026-09-06T00:00:00+08:00", "createdTo": "2026-09-07T00:00:00+08:00"}
	got, err := normalizeExportTaskQuery("user", input)
	if err != nil || !reflect.DeepEqual(got, input) {
		t.Fatalf("export lost list filters: got=%v err=%v", got, err)
	}
	if _, err := normalizeExportTaskQuery("user", map[string]any{"roleId": -1}); err == nil {
		t.Fatal("negative role ID must be rejected")
	}
}

func TestUserSearchHonorsFieldPermissions(t *testing.T) {
	for _, field := range []string{"phone", "email", "realName"} {
		input := &model.UserListInput{}
		switch field {
		case "phone":
			input.Phone = "123"
		case "email":
			input.Email = "example"
		case "realName":
			input.RealName = "Admin"
		}
		if err := validateUserSearchFields(newFieldPermissionSet([]string{"system:user." + field + ":hidden"}), input); err == nil {
			t.Errorf("hidden %s must not be searchable through row counts", field)
		}
		if err := validateUserSearchFields(newFieldPermissionSet([]string{"system:user." + field + ":readonly"}), input); err != nil {
			t.Errorf("visible %s must be searchable: %v", field, err)
		}
	}
}
