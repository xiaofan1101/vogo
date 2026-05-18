package middleware

import (
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
)

func TestUnhandledHttpStatusUsesErrorResponse(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		code, message, ok := responseForUnhandledHttpStatus(http.StatusNotFound)
		t.Assert(ok, true)
		t.Assert(code, consts.CodeError)
		t.Assert(message, "Not Found")

		_, _, ok = responseForUnhandledHttpStatus(http.StatusOK)
		t.Assert(ok, false)
	})
}
