package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/envelope"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestEncryptionCheckIsReadOnlyPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := t.Context()
	envelope.ResetCaches()
	raw, fp, err := envelope.GenerateLocalKey()
	if err != nil {
		t.Fatal(err)
	}
	path, err := envelope.SaveLocalKey(raw, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(path)
		envelope.ReloadLocalKeys(context.Background())
		envelope.ResetCaches()
	})
	s := envelope.DefaultSettings()
	s.Current = &envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fp}
	signing, err := envelope.NewSigningKey(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	s.SigningKey = signing
	marshal := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := snowflake.GenID()
	exec(`INSERT INTO shared.sys_config(id,tenant_id,group_name,name,key,value,type)
        VALUES ($1,'default','encryption','test','encryption.settings',$2,'string')`, id, marshal(s))
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id='default' AND id=$1", id)
	})
	peer := envelope.ProbeResult{Status: "ok", Ref: s.Current.Ref().String()}
	exec(`INSERT INTO public.server_node(node_id,instance_id,hostname,lease_until,master_key_probe,master_key_probed_at)
        VALUES(1015,'diagnosis','other',NOW()+interval '1 minute',$1::jsonb,NOW())`, marshal(peer))
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=1015 AND instance_id='diagnosis'")
	})
	versions := func() string {
		t.Helper()
		v, err := g.DB().GetValue(ctx, `SELECT concat(
            (SELECT xmin::text FROM shared.sys_config WHERE tenant_id='default' AND id=$1),
            (SELECT string_agg(node_id::text || '-' || xmin::text, ',' ORDER BY node_id) FROM public.server_node))`, id)
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}
	check := func(want int, fragment string) string {
		t.Helper()
		before := versions()
		var out, diag bytes.Buffer
		code := checkEncryption(ctx, &out, &diag)
		if code != want || !strings.Contains(out.String(), fragment) || !strings.Contains(out.String(), fp) {
			t.Errorf("exit %d, want %d with %s", code, want, fragment)
		}
		// 脚本按行解析标准输出，日志只能写到诊断输出。
		for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
			if !slices.ContainsFunc([]string{"local ", "check=", "directory=", "node="}, func(prefix string) bool {
				return strings.HasPrefix(line, prefix)
			}) {
				t.Fatalf("stdout must hold only check results, got %q", line)
			}
		}
		for _, private := range []string{raw, signing, "secret-cause"} {
			if strings.Contains(out.String()+diag.String(), private) {
				t.Fatal("sensitive diagnostic output")
			}
		}
		if before != versions() {
			t.Fatal("diagnosis changed settings or node rows")
		}
		return diag.String()
	}
	check(0, "check=signing status=ok")
	peer.Status, peer.Check, peer.Reason = "fail", "wrap", "key_file_missing"
	exec("UPDATE public.server_node SET master_key_probe=$1::jsonb WHERE node_id=1015", marshal(peer))
	check(2, "reason=key_file_missing")
	peer.Reason = "secret-cause"
	exec("UPDATE public.server_node SET master_key_probe=$1::jsonb WHERE node_id=1015", marshal(peer))
	check(2, "status=expired")
	s.SigningKey = "secret-cause"
	exec("UPDATE shared.sys_config SET value=$1 WHERE id=$2", marshal(s), id)
	if diag := check(1, "reason=signing_unreadable"); !strings.Contains(diag, "主密钥探测失败") {
		t.Fatalf("the failure cause must be logged to the diagnostic output, got %q", diag)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(1, "reason=key_file_missing")
}
