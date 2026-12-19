package pgmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// 两个连接基于同一份原顺序提交。只有先拿到锁的那次可以写，另一次必须重新读取。
func TestSiblingOrderPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	transaction := func(fn func(gdb.TX, *gdb.Model) error) error {
		return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if err := enterTenantWithLogsTx(tx, tenant, 0); err != nil {
				return err
			}
			return fn(tx, tx.Model("admin_post").Ctx(ctx).Safe().Where("tenant_id", tenant))
		})
	}
	if err := transaction(func(tx gdb.TX, group *gdb.Model) error {
		first, err := ManualOrder(group, nil, true, 0)
		if err != nil || first != 1 {
			return fmt.Errorf("empty group: %v %v", first, err)
		}
		zero := 0
		position, err := ManualOrder(group, &zero, true, 0)
		if err != nil || position != 0 {
			return fmt.Errorf("explicit zero: %v %v", position, err)
		}
		unchanged, err := ManualOrder(group, nil, false, 0)
		if err != nil || unchanged != nil {
			return fmt.Errorf("unmodified order: %v %v", unchanged, err)
		}
		_, err = tx.Exec(`INSERT INTO admin_post (tenant_id,id,name,code,sort) VALUES ($1,1,'a','A',1),($1,2,'b','B',1),($1,3,'c','C',3)`, tenant)
		if err != nil {
			return err
		}
		if _, err := ManualOrder(group, nil, true, 3); err == nil {
			return errors.New("overflow accepted")
		}
		next, err := ManualOrder(group, nil, true, 0)
		if err != nil || next != 4 {
			return fmt.Errorf("append: %v %v", next, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	old := []int64{1, 2, 3}
	aborted := errors.New("injected update failure")
	write := func(ids []int64, fail bool) error {
		return transaction(func(tx gdb.TX, group *gdb.Model) error {
			count := 0
			return Reorder(ctx, tx, tenant, "admin_post", 0, old, ids, group, nil, func(id int64, position int) error {
				count++
				if fail && count == 2 {
					return aborted
				}
				_, err := group.Where("id", id).Data(g.Map{"sort": position}).Update()
				return err
			})
		})
	}
	if err := write([]int64{3, 2, 1}, true); !errors.Is(err, aborted) {
		t.Fatalf("expected a rollback, got %v", err)
	}
	done := make(chan error, 2)
	for _, ids := range [][]int64{{3, 2, 1}, {2, 3, 1}} {
		go func() { done <- write(ids, false) }()
	}
	a, b := <-done, <-done
	if (a == nil) == (b == nil) {
		t.Fatalf("expected one winner, got %v / %v", a, b)
	}
	if err := transaction(func(tx gdb.TX, group *gdb.Model) error {
		rows, err := group.Fields("id").Order("sort,id").Array()
		if err != nil {
			return err
		}
		ids := make([]int64, len(rows))
		for i, row := range rows {
			ids[i] = row.Int64()
		}
		if !slices.Equal(ids, []int64{2, 3, 1}) && !slices.Equal(ids, []int64{3, 2, 1}) {
			return fmt.Errorf("mixed result: %v", ids)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
