package main

import (
	"context"
	"reflect"
	"testing"

	"vogo/internal/test/sqlrecord"
)

func testCatalog() map[string]*table {
	return map[string]*table{
		"sys_log": {Name: "sys_log", Partitioned: true, Columns: []column{
			{Name: "id", TypName: "int8"}, {Name: "tenant_id", TypName: "varchar"}, {Name: "username", TypName: "varchar"},
			{Name: "created_at", TypName: "timestamptz"}, {Name: "user_id", TypName: "int8"},
		}},
		"admin_user": {Name: "admin_user", Partitioned: true, Columns: []column{
			{Name: "id", TypName: "int8"}, {Name: "tenant_id", TypName: "varchar"}, {Name: "nickname", TypName: "varchar"},
		}},
	}
}

func TestBindPlaceholdersResolvesAliasesListsAndInserts(t *testing.T) {
	catalog := testCatalog()
	got := bindPlaceholders(`SELECT l.id FROM "sys_log" AS l LEFT JOIN admin_user u ON u.id = l.user_id
		WHERE ("l"."tenant_id"=$1) AND (l.username ILIKE $2) AND l.created_at >= $3 AND u.id IN ($4,$5)`, catalog)
	want := map[int]binding{1: {"sys_log", "tenant_id", "="}, 2: {"sys_log", "username", "ILIKE"}, 3: {"sys_log", "created_at", ">="},
		4: {"admin_user", "id", "IN"}, 5: {"admin_user", "id", "IN"}}
	for n, w := range want {
		if got[n] == nil || *got[n] != w {
			t.Errorf("$%d bound to %+v, want %+v", n, got[n], w)
		}
	}
	insert := bindPlaceholders(`INSERT INTO "sys_log"("id","tenant_id","username") VALUES($1,$2,$3),($4,$5,$6)`, catalog)
	if insert[4] == nil || insert[4].column != "id" || insert[6].column != "username" || insert[4].op != "INSERT" {
		t.Errorf("batch insert placeholders must map to their columns, got %+v %+v", insert[4], insert[6])
	}
}

func TestUpdateAssignmentsAreNotTreatedAsLookups(t *testing.T) {
	got := bindPlaceholders(`UPDATE "admin_user" SET "nickname"=$1,"id"=$2 WHERE ("id"=$3) AND ("tenant_id"=$4)`, testCatalog())
	if got[1].op != "SET" || got[2].op != "SET" {
		t.Errorf("SET values must be marked as assignments, got %+v %+v", got[1], got[2])
	}
	if got[3].op != "=" || got[4].column != "tenant_id" {
		t.Errorf("WHERE placeholders must stay lookups, got %+v %+v", got[3], got[4])
	}
}

func TestRowsForFollowsTheClassFactors(t *testing.T) {
	n := int64(10_000_000)
	cases := []struct {
		t    profileTable
		want int64
	}{
		{profileTable{Class: "hot"}, n},
		{profileTable{Class: "log"}, n / 10},
		{profileTable{Class: "entity"}, n / 5},
		{profileTable{Class: "entity", Factor: 0.5}, n / 2},
		{profileTable{Class: "org"}, n / 100},
		{profileTable{Class: "conf"}, confRows},
		{profileTable{Class: "log", Rows: 42}, 42},
	}
	for _, c := range cases {
		if got := rowsFor(c.t, n); got != c.want {
			t.Errorf("rowsFor(%+v) = %d, want %d", c.t, got, c.want)
		}
	}
	if got := rowsFor(profileTable{Class: "org"}, 1_000_000_000); got != orgRowCap {
		t.Errorf("org tables must stop at %d rows, got %d", orgRowCap, got)
	}
}

// 连库前按行精确比对容器发布的端口：1543 不能被 15433 匹配上。
func TestPublishesPortMatchesWholeLines(t *testing.T) {
	output := "127.0.0.1:15433\n[::1]:15433\n"
	if !publishesPort(output, "127.0.0.1:15433") {
		t.Fatal("the published port must match")
	}
	if publishesPort(output, "127.0.0.1:1543") {
		t.Fatal("a port prefix must not match")
	}
}

// 状态多是代码里写死的常量（领队列、取消告警事件）：换成大库里的常见值会把只碰少量行的语句测成扫一大片。
func TestStatusArgumentsKeepTheCapturedValue(t *testing.T) {
	catalog := map[string]*table{
		"job_alert_event": {Name: "job_alert_event", Partitioned: true, Columns: []column{
			{Name: "id", TypName: "int8"}, {Name: "tenant_id", TypName: "varchar"}, {Name: "rule_id", TypName: "int8"},
			{Name: "status", TypName: "varchar"}, {Name: "channel", TypName: "varchar"}, {Name: "error_message", TypName: "text"},
		}, Enums: map[string][]string{"status": {"queued", "sending", "sent", "failed", "cancelled"}, "channel": {"email", "sms"}}},
		"sys_attachment_delete_queue": {Name: "sys_attachment_delete_queue", Partitioned: true, Columns: []column{
			{Name: "id", TypName: "int8"}, {Name: "tenant_id", TypName: "varchar"}, {Name: "status", TypName: "varchar"},
			{Name: "path", TypName: "varchar"},
		}},
	}
	b := newBinder(nil, catalog, "big")
	b.pools["job_alert_event.rule_id"] = []any{int64(7)}
	b.pools["sys_attachment_delete_queue.path"] = []any{"a/b.png"}
	shape := &sqlrecord.Shape{SQL: `UPDATE "job_alert_event" SET "status"=$1,"error_message"=$2 WHERE ("tenant_id"=$3) AND ("rule_id" IN ($4)) AND ("status" IN ($5,$6)) AND ("channel"=$7)`,
		Samples: [][]sqlrecord.Arg{{{Kind: "str", Value: "cancelled"}, {Kind: "str", Value: ""}, {Kind: "str", Value: "t1"},
			{Kind: "int", Value: "42"}, {Kind: "str", Value: "queued"}, {Kind: "str", Value: "failed"}, {Kind: "str", Value: "email"}}}}
	_, args := b.prepare(context.Background(), shape).build("base", nil)
	want := []any{"cancelled", "", "big", int64(7), "queued", "failed", "email"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("status and enum values must stay as captured, got %v want %v", args, want)
	}
	// 没有 CHECK 约束的状态列按列名认；其余按业务键查的列照旧换成大库里的值
	queue := &sqlrecord.Shape{SQL: `SELECT "id" FROM "sys_attachment_delete_queue" WHERE ("tenant_id"=$1) AND (status = $2) AND ("path"=$3)`,
		Samples: [][]sqlrecord.Arg{{{Kind: "str", Value: "t1"}, {Kind: "str", Value: "pending"}, {Kind: "str", Value: "fixture.png"}}}}
	_, args = b.prepare(context.Background(), queue).build("base", nil)
	if want = []any{"big", "pending", "a/b.png"}; !reflect.DeepEqual(args, want) {
		t.Fatalf("got %v want %v", args, want)
	}
}
