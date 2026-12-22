package system

import (
	"github.com/gogf/gf/v2/util/gconv"
)

func IdentityDTO[T any](value any) (*T, error) {
	var output T
	err := gconv.Struct(value, &output)
	return &output, err
}
