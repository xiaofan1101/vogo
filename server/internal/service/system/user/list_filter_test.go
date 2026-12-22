package user

import (
	"testing"

	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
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
		_, err := listfilter.ParseListCreatedRange(test.from, test.to)
		if (err == nil) != test.valid {
			t.Errorf("range %q, %q: %v", test.from, test.to, err)
		}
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
		if err := validateUserSearchFields(systemaccess.NewFieldPermissionSet([]string{"system:user." + field + ":hidden"}), input); err == nil {
			t.Errorf("hidden %s must not be searchable through row counts", field)
		}
		if err := validateUserSearchFields(systemaccess.NewFieldPermissionSet([]string{"system:user." + field + ":readonly"}), input); err != nil {
			t.Errorf("visible %s must be searchable: %v", field, err)
		}
	}
}
