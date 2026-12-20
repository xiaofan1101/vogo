package flowcenter

import (
	"github.com/gogf/gf/v2/util/gconv"
)

func Convert[T any](v any) (T, error) { var out T; err := gconv.Struct(v, &out); return out, err }

func Reply[T any](v any, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	out, e := Convert[T](v)
	return &out, e
}
