package system

import (
	"strings"

	"vogo/internal/fieldpolicy"
)

type fieldPermissionSet map[string]struct{}

func (s fieldPermissionSet) Allows(code string) bool {
	if _, ok := s["*"]; ok {
		return true
	}
	_, ok := s[code]
	return ok
}

func (s fieldPermissionSet) CanEdit(resource, field string) bool {
	return s.policyFor(resource, field).CanEdit(resource, field)
}

func (s fieldPermissionSet) CanView(resource, field string) bool {
	return s.policyFor(resource, field).CanView(resource, field)
}

func (s fieldPermissionSet) Mode(resource, field string) string {
	if _, ok := s["*"]; ok {
		return fieldPermissionEditable
	}
	base := resource + "." + field
	if _, ok := s[base+":"+fieldPermissionHidden]; ok {
		return fieldPermissionHidden
	}
	if _, ok := s[base+":"+fieldPermissionReadonly]; ok {
		return fieldPermissionReadonly
	}
	if _, ok := s[base+":"+fieldPermissionEditable]; ok {
		return fieldPermissionEditable
	}
	return defaultFieldPermissionMode(resource, field)
}

func (s fieldPermissionSet) policy() fieldpolicy.Policy {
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
func (s fieldPermissionSet) policyFor(resource, field string) fieldpolicy.Policy {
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

func newFieldPermissionSet(values []string) fieldPermissionSet {
	trimmed := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			trimmed = append(trimmed, value)
		}
	}
	set := make(fieldPermissionSet, len(trimmed))
	for _, value := range trimmed {
		set[value] = struct{}{}
	}
	return set
}

func requestedIDsAllowed(requested, allowed []int64) bool {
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
