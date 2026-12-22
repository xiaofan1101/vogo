package access

import (
	"strings"

	"vogo/internal/library/fieldpolicy"
)

type FieldPermissionSet map[string]struct{}

func (s FieldPermissionSet) Allows(code string) bool {
	if _, ok := s["*"]; ok {
		return true
	}
	_, ok := s[code]
	return ok
}

func (s FieldPermissionSet) CanEdit(resource, field string) bool {
	return s.policyFor(resource, field).CanEdit(resource, field)
}

func (s FieldPermissionSet) CanView(resource, field string) bool {
	return s.policyFor(resource, field).CanView(resource, field)
}

func (s FieldPermissionSet) Mode(resource, field string) string {
	if _, ok := s["*"]; ok {
		return FieldPermissionEditable
	}
	base := resource + "." + field
	if _, ok := s[base+":"+FieldPermissionHidden]; ok {
		return FieldPermissionHidden
	}
	if _, ok := s[base+":"+FieldPermissionReadonly]; ok {
		return FieldPermissionReadonly
	}
	if _, ok := s[base+":"+FieldPermissionEditable]; ok {
		return FieldPermissionEditable
	}
	return DefaultFieldPermissionMode(resource, field)
}

func (s FieldPermissionSet) policy() fieldpolicy.Policy {
	p := fieldpolicy.Policy{}
	for code := range s {
		if code == "*" {
			p["*"] = "editable"
			continue
		}
		i := strings.LastIndexByte(code, ':')
		if i < 0 {
			continue
		}
		ref, mode := code[:i], code[i+1:]
		if p[ref] == "hidden" || p[ref] == "readonly" && mode == "editable" {
			continue
		}
		p[ref] = mode
	}
	return p
}

// Row serialization must not rebuild the entire catalog for every cell.
func (s FieldPermissionSet) policyFor(resource, field string) fieldpolicy.Policy {
	if s.Allows("*") {
		return fieldpolicy.Policy{"*": "editable"}
	}
	p := fieldpolicy.Policy{}
	var include func(string)
	include = func(ref string) {
		if _, seen := p[ref]; seen {
			return
		}
		i := strings.IndexByte(ref, '.')
		if i < 0 {
			return
		}
		p[ref] = s.Mode(ref[:i], ref[i+1:])
		if item, ok := fieldpolicy.FieldFor(ref); ok {
			for _, source := range item.Sources {
				include(source)
			}
		}
	}
	include(resource + "." + field)
	return p
}

func NewFieldPermissionSet(values []string) FieldPermissionSet {
	trimmed := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			trimmed = append(trimmed, value)
		}
	}
	set := make(FieldPermissionSet, len(trimmed))
	for _, value := range trimmed {
		set[value] = struct{}{}
	}
	return set
}

func RequestedIDsAllowed(requested, allowed []int64) bool {
	allowedSet := make(map[int64]struct{}, len(allowed))
	for _, id := range allowed {
		allowedSet[id] = struct{}{}
	}
	for _, id := range requested {
		if _, ok := allowedSet[id]; !ok {
			return false
		}
	}
	return true
}
