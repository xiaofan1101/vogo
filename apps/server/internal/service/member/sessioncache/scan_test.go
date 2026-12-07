package sessioncache

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
)

type fakePatternSessionStore struct {
	result *gvar.Var
	doErr  error
	delErr error
}

func (s *fakePatternSessionStore) Do(_ context.Context, _ string, _ ...any) (*gvar.Var, error) {
	return s.result, s.doErr
}

func (s *fakePatternSessionStore) Del(_ context.Context, _ ...string) (int64, error) {
	return 0, s.delErr
}

func TestPortalMemberSessionRevocationReturnsTheOriginalRedisError(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("redis unavailable")

	if err := deleteRedisKeysByPatternWithStore(ctx, &fakePatternSessionStore{doErr: sentinel}, "portal:member:session:tenant-a:1:*"); err != sentinel {
		t.Fatalf("expected original scan error, got %v", err)
	}
	if err := deleteRedisKeysByPatternWithStore(ctx, &fakePatternSessionStore{
		result: gvar.New([]interface{}{"0", []string{"portal:member:session:tenant-a:1:s1"}}),
		delErr: sentinel,
	}, "portal:member:session:tenant-a:1:*"); err != sentinel {
		t.Fatalf("expected original delete error, got %v", err)
	}
}

func TestParseScanPageSupportsRedisStringSlices(t *testing.T) {
	cursor, keys, ok := parseScanPage([]interface{}{"17", []string{"portal:member:session:tenant-a:1:s1", "portal:member:session:tenant-a:1:s2"}})
	if !ok || cursor != 17 || len(keys) != 2 || keys[0] != "portal:member:session:tenant-a:1:s1" || keys[1] != "portal:member:session:tenant-a:1:s2" {
		t.Fatalf("unexpected scan page: cursor=%d keys=%v ok=%v", cursor, keys, ok)
	}
}
