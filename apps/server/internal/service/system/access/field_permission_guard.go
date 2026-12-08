package access

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
)

// PrepareFieldParams checks actual submitted changes and restores omitted,
// restricted values before full-record DTOs are bound. The guard sees what GoFrame
// binds: object parameters submitted as JSON strings are expanded first (GoFrame
// decodes them into the DTO), and keys that differ from a declared key only by
// case folding or symbols are rejected, because GoFrame binds them to the same
// field while this guard looks them up by exact name.
// Hidden fields submitted by the client are denied before any record is read;
// read-only fields are compared with the stored value, but only on records within
// the operator's data scope: the service's own scope check runs first, so a record
// out of scope gets the service's answer whatever the submitted values. With
// several records there is no single value to restore, so an omitted restricted
// field is denied. The record read shares the request's tenant transaction but
// takes no row locks: services lock and re-check what they write, and a guard lock
// taken ahead of a service's own lock order (such as the tenant grant lock) could
// deadlock. No values are returned to the client.
func PrepareFieldParams(ctx context.Context, route fieldpolicy.Route, params map[string]any) (map[string]any, error) {
	return prepareFieldParams(ctx, route, params, true)
}

// prepareFieldParams with clientParams false re-checks a complete service input
// whose every field is present (restored values included), so hidden fields are
// compared like read-only ones instead of being denied for being present.
func prepareFieldParams(ctx context.Context, route fieldpolicy.Route, rawParams map[string]any, clientParams bool) (map[string]any, error) {
	params, err := fieldpolicy.ExpandParams(route, rawParams)
	if err != nil {
		var duplicate fieldpolicy.DuplicateParamKeyError
		if errors.As(err, &duplicate) {
			return nil, inputerror.Invalid("field_permission.param_key_duplicate", i18n.Params{"key": duplicate.Key})
		}
		return nil, err
	}
	if key, aliased := fieldpolicy.NonCanonicalParamKey(route, params); aliased {
		return nil, inputerror.Invalid("field_permission.param_name_invalid", i18n.Params{"name": key})
	}
	policy, _, ok := fieldpolicy.Current(ctx)
	if !ok {
		return nil, nil
	}
	if err := fieldpolicy.ValidateQueries(policy, route, params); err != nil {
		return nil, err
	}
	info, ok := fieldpolicy.ResourceFor(route.Resource)
	if !ok {
		return nil, nil
	}
	restricted := map[string]fieldpolicy.Field{}
	columns := []string{"id"}
	for input, ref := range route.Inputs {
		field, exists := fieldpolicy.FieldFor(ref)
		if !exists || !field.Writable || field.FixedReason != "" || policy.CanEdit(route.Resource, field.Code) {
			continue
		}
		restricted[input] = field
		if field.Column != "" {
			columns = append(columns, field.Column)
		}
		if route.Resource == "config-center:item" && field.Code == "value" {
			columns = append(columns, "is_secret")
		}
	}
	if len(restricted) == 0 {
		return nil, nil
	}
	// Immutable history is produced by existing commands, never arbitrary updates.
	if info.ReadOnly {
		return nil, nil
	}
	// A hidden field is denied as soon as the client submits it, before any record is
	// read: comparing it with the stored value would reveal whether a guess was right.
	for input, field := range restricted {
		if !clientParams || policy.CanView(route.Resource, field.Code) {
			continue
		}
		if _, submitted := fieldpolicy.GetPath(params, strings.Split(input, ".")); submitted {
			return nil, fieldpolicy.Denied()
		}
	}
	result := map[string]any{}
	ids := gconv.Strings(params[route.RecordKey])
	if route.RecordKey == "" {
		ids = nil
	}
	validIDs := []string{}
	for _, id := range ids {
		if id != "" && id != "0" {
			validIDs = append(validIDs, id)
		}
	}
	slices.Sort(validIDs)
	validIDs = slices.Compact(validIDs)
	if len(validIDs) > 1000 {
		return nil, fieldpolicy.Denied()
	}
	slices.Sort(columns)
	columns = slices.Compact(columns)
	return result, tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		records, err := loadFieldRecordsTx(ctx, tx, route.Resource, columns, validIDs)
		if err != nil {
			return err
		}
		projections := map[string]map[string]any{}
		for _, row := range records {
			if row["id"] == nil {
				continue
			}
			id := row["id"].String()
			projection, err := fieldpolicy.ReadProjection(ctx, tx, route.Resource, id)
			if err != nil {
				return err
			}
			projections[id] = projection
		}
		for input, field := range restricted {
			submitted, present := fieldpolicy.GetPath(params, strings.Split(input, "."))
			for _, row := range records {
				var stored any
				if field.Column != "" && row[field.Column] != nil {
					stored = row[field.Column].Interface()
				}
				rawStored := stored
				if len(field.ColumnPath) > 0 {
					stored, _ = fieldpolicy.GetPath(stored, field.ColumnPath)
				}
				var projection map[string]any
				if row["id"] != nil {
					projection = projections[row["id"].String()]
				}
				projected, projectedOK := fieldpolicy.GetPath(projection, strings.Split(input, "."))
				if projectedOK {
					stored = projected
				}
				if route.Resource == "config-center:item" && field.Code == "value" && row["is_secret"].Bool() {
					if present && !(gconv.Bool(params["keepSecret"]) && gconv.String(submitted) == "") {
						return fieldpolicy.Denied()
					}
					result["keepSecret"], result["value"] = true, ""
					continue
				}
				if input == "enabled" && stored != nil && !projectedOK {
					stored = gconv.String(stored) == "enabled" || gconv.String(stored) == "1"
				}
				if input == "draining" && stored != nil {
					stored = gconv.String(stored) == "draining"
				}
				if present {
					if !fieldpolicy.Equivalent(submitted, stored) && !emptyNewField(submitted, stored, len(validIDs) == 0) {
						return fieldpolicy.Denied()
					}
				} else if len(validIDs) > 1 {
					return fieldpolicy.Denied()
				} else if len(validIDs) == 1 {
					if field.Column == "" && !projectedOK {
						return fieldpolicy.Denied()
					}
					if strings.Contains(input, ".") && len(field.ColumnPath) > 0 {
						root := strings.Split(input, ".")[0]
						result[root] = fieldpolicy.MergeObject(rawStored, params[root])
					} else {
						result[input] = stored
					}
				}
			}
		}
		return nil
	})
}

// loadFieldRecordsTx reads the records to compare. Without IDs the request creates
// a record and is compared with an empty one. Every record that exists first passes
// the service's own data-scope check (fieldpolicy.CheckRecordAccess) before any
// field is compared: a record out of the operator's scope gets the service's error,
// whatever the submitted values are. A record the guard cannot read is denied: the
// guard reads in the operator's tenant, while platform routes write the tenant named
// in the request, so an unread record would otherwise skip every comparison and let
// restricted fields through.
func loadFieldRecordsTx(ctx context.Context, tx gdb.TX, resource string, columns, ids []string) (gdb.Result, error) {
	if len(ids) == 0 {
		return gdb.Result{gdb.Record{}}, nil
	}
	query := fieldRecordModel(ctx, tx, resource)
	if query == nil {
		return nil, fieldpolicy.Denied()
	}
	records, err := query.Fields(columns).WhereIn("id", ids).Order("id ASC").All()
	if err != nil {
		return nil, err
	}
	for _, row := range records {
		if err := fieldpolicy.CheckRecordAccess(ctx, tx, resource, row["id"].String()); err != nil {
			return nil, err
		}
	}
	if len(records) != len(ids) {
		return nil, fieldpolicy.Denied()
	}
	return records, nil
}

func emptyNewField(submitted, stored any, create bool) bool {
	if !create || stored != nil {
		return false
	}
	value := gconv.String(submitted)
	return value == "" || value == "0" || value == "false" || value == "[]" || value == "null"
}

// ValidateFieldServiceInput is also called by imports and the bounded user/member
// write transaction. It does not rely on response middleware to protect writes.
func ValidateFieldServiceInput(ctx context.Context, resource string, input any) error {
	policy, err := CurrentFieldPolicy(ctx)
	if err != nil {
		return err
	}
	route, ok := fieldpolicy.Catalog.Routes["POST /admin/"+strings.TrimPrefix(resource, "system:")+"/edit"]
	if resource == "member:tenant-member" {
		route, ok = fieldpolicy.Catalog.Routes["POST /admin/member/edit"]
	}
	if !ok {
		return fieldpolicy.Denied()
	}
	params := map[string]any{}
	for key, value := range gconv.Map(input) {
		params[strings.ToLower(key[:1])+key[1:]] = value
	}
	_, err = prepareFieldParams(fieldpolicy.With(ctx, policy, resource), route, params, false)
	return err
}
