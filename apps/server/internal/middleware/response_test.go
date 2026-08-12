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

func TestHttpStatusForBusinessErrorCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(httpStatusForErrorCode(consts.CodePasswordWrong), http.StatusBadRequest)
		t.Assert(httpStatusForErrorCode(consts.CodeUserNotFound), http.StatusBadRequest)
		t.Assert(httpStatusForErrorCode(consts.CodeNoPermission), http.StatusForbidden)
		t.Assert(httpStatusForErrorCode(consts.CodeDbError), http.StatusInternalServerError)
	})
}

func TestResponseHandlerSkipsExplicitNoBodyStatuses(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldSkipResponseBody(http.StatusNotModified, 0), true)
		t.Assert(shouldSkipResponseBody(http.StatusNoContent, 0), true)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 0), false)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 10), true)
	})
}
