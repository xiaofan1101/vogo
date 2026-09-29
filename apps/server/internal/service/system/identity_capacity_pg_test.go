package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/processcheck"
	"vogo/utility"
)

type identityCapacityScenario struct {
	name                    string
	tenants, sources, users int
	slowEvery               int
	fastDelay, slowDelay    time.Duration
}

type identityCapacityReport struct {
	Scenario                                      string `json:"scenario"`
	Tenants, Sources, UsersPerSource              int
	SlowSources                                   int
	FastReadMS, SlowReadMS                        int64
	ScanPeakCandidates                            int
	ElapsedMS, QueueP50MS, QueueP95MS, QueueMaxMS int64
	CompletionP95MS, LatestTenantFirstStartMS     int64
	FreshnessBudgetMS                             int64
	FreshnessBudgetMisses                         int
	MaxWorkers, MaxTenantWorkers                  int
	PeakHeapBytes                                 uint64
	PeakGoroutines, PeakDBOpen, PeakDBInUse       int
	DBWaitCount                                   int64
	DBWaitMS                                      int64
}

// This is a local capacity experiment, not a production throughput SLO. It runs
// the real scan/claim/plan/apply path; only the upstream directory read is timed.
func TestIdentityDispatcherCapacityPostgres(t *testing.T) {
	processcheck.Require(t, "VOGO_RUN_CAPACITY_TESTS")
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("c", 32))
	for _, scenario := range []identityCapacityScenario{
		{name: "baseline", tenants: 24, sources: 2, users: 10, fastDelay: 50 * time.Millisecond},
		{name: "slow_sources", tenants: 40, sources: 4, users: 10, slowEvery: 10, fastDelay: 50 * time.Millisecond, slowDelay: 5 * time.Second},
		{name: "pending_overflow", tenants: 24, sources: 32, users: 2, slowEvery: 8, fastDelay: 50 * time.Millisecond, slowDelay: 2 * time.Second},
		{name: "large_directory", tenants: 8, sources: 2, users: 1000, fastDelay: 50 * time.Millisecond},
	} {
		t.Run(scenario.name, func(t *testing.T) { runIdentityCapacity(t, scenario) })
	}
}

func runIdentityCapacity(t *testing.T, scenario identityCapacityScenario) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	tenantIDs, delays, runIDs := seedIdentityCapacity(t, ctx, scenario)
	report := identityCapacityReport{Scenario: scenario.name, Tenants: len(tenantIDs), Sources: len(delays), UsersPerSource: scenario.users, FastReadMS: scenario.fastDelay.Milliseconds(), SlowReadMS: scenario.slowDelay.Milliseconds(), FreshnessBudgetMS: 30_000}
	for _, delay := range delays {
		if delay > scenario.fastDelay {
			report.SlowSources++
		}
	}
	started := time.Now()
	// Model a simultaneous burst with 30s of remaining source freshness. These
	// are fresh test fixtures; production timestamps and leases are untouched.
	for _, tenant := range tenantIDs {
		err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			if _, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant}).Data(do.AdminIdentitySource{LastSyncAt: gtime.New(started.Add(-30 * time.Second))}).Update(); err != nil {
				return err
			}
			_, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "queued"}).Data(do.AdminIdentitySyncRun{CreatedAt: gtime.New(started)}).Update()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	reads, completed := map[int64]int{}, map[int64]int64{}
	activeTenants, firstStarts := map[string]int{}, map[string]int64{}
	active, maxWorkers, maxTenant := 0, 0, 0
	maxCandidates := 0
	var failures []error
	snapshot := directory.Snapshot{Departments: []directory.Department{{ID: "root", Name: "研发"}, {ID: "team", ParentID: "root", Name: "工程"}}}
	for i := 0; i < scenario.users; i++ {
		snapshot.Users = append(snapshot.Users, directory.User{ID: fmt.Sprintf("user-%d", i), Username: fmt.Sprintf("load-user-%d", i), Name: "测试员工", Active: true, DepartmentIDs: []string{"team"}, PrimaryDepartmentID: "team"})
	}
	cursor := ""
	done := make(chan struct{})
	go func() {
		defer close(done)
		runIdentityDispatcher(ctx, time.Second, func(ctx context.Context) ([]identityCandidate, error) {
			candidates, err := scanIdentityCandidates(ctx, &cursor)
			maxCandidates = max(maxCandidates, len(candidates))
			return candidates, err
		}, func(ctx context.Context, candidate identityCandidate) error {
			if _, ours := delays[candidate.SourceID]; !ours {
				return nil
			}
			mu.Lock()
			active++
			activeTenants[candidate.TenantID]++
			maxWorkers, maxTenant = max(maxWorkers, active), max(maxTenant, activeTenants[candidate.TenantID])
			mu.Unlock()
			defer func() { mu.Lock(); active--; activeTenants[candidate.TenantID]--; mu.Unlock() }()
			called := false
			err := IdentitySource().processIdentitySyncWithReader(ctx, candidate.SourceID, func(ctx context.Context, _ directory.Config) (directory.Snapshot, error) {
				called = true
				mu.Lock()
				reads[candidate.SourceID]++
				if _, exists := firstStarts[candidate.TenantID]; !exists {
					firstStarts[candidate.TenantID] = time.Since(started).Milliseconds()
				}
				mu.Unlock()
				timer := time.NewTimer(delays[candidate.SourceID])
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return directory.Snapshot{}, ctx.Err()
				case <-timer.C:
				}
				// Applying a snapshot sorts its users. Every invocation owns its slice.
				copy := snapshot
				copy.Users = append([]directory.User(nil), snapshot.Users...)
				return copy, nil
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
			}
			if called {
				completed[candidate.SourceID] = time.Since(started).Milliseconds()
			}
			return err
		})
	}()
	defer func() { cancel(); <-done }()
	sample := func() {
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		report.PeakHeapBytes = max(report.PeakHeapBytes, memory.HeapAlloc)
		report.PeakGoroutines = max(report.PeakGoroutines, runtime.NumGoroutine())
		open, inUse := 0, 0
		var waits, waitMS int64
		for _, item := range g.DB().Stats(ctx) {
			stats := item.Stats()
			open += stats.OpenConnections
			inUse += stats.InUse
			waits += stats.WaitCount
			waitMS += stats.WaitDuration.Milliseconds()
		}
		report.PeakDBOpen, report.PeakDBInUse = max(report.PeakDBOpen, open), max(report.PeakDBInUse, inUse)
		report.DBWaitCount, report.DBWaitMS = waits, waitMS
	}
	sample()
	initialWaits, initialWaitMS := report.DBWaitCount, report.DBWaitMS
	processcheck.Wait(t, 150*time.Second, "all durable identity jobs applied", func() (bool, error) {
		sample()
		mu.Lock()
		defer mu.Unlock()
		if len(failures) > 0 {
			return false, failures[0]
		}
		return len(completed) == len(delays), nil
	})
	cancel()
	<-done
	report.ElapsedMS = time.Since(started).Milliseconds()
	report.MaxWorkers, report.MaxTenantWorkers = maxWorkers, maxTenant
	report.ScanPeakCandidates = maxCandidates
	report.DBWaitCount -= initialWaits
	report.DBWaitMS -= initialWaitMS
	if maxWorkers > identityWorkerCount || maxTenant > identityTenantWorkers || len(firstStarts) != scenario.tenants {
		t.Fatalf("worker bounds or tenant coverage failed: global=%d tenant=%d started=%d", maxWorkers, maxTenant, len(firstStarts))
	}
	if scenario.name == "pending_overflow" && maxCandidates <= identityPendingLimit {
		t.Fatalf("did not exercise pending cache overflow: candidates=%d", maxCandidates)
	}
	for _, first := range firstStarts {
		report.LatestTenantFirstStartMS = max(report.LatestTenantFirstStartMS, first)
	}
	var completions, queues []int64
	for source, elapsed := range completed {
		if reads[source] != 1 {
			t.Fatalf("source %d was read %d times", source, reads[source])
		}
		completions = append(completions, elapsed)
		if elapsed > report.FreshnessBudgetMS {
			report.FreshnessBudgetMisses++
		}
	}
	// Confirm durable publication and organization ownership, not just callback completion.
	for _, tenant := range tenantIDs {
		readCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
		err := tenancy.Service().WithTenantContext(readCtx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var rows []entity.AdminIdentitySyncRun
			if err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant}).WhereIn("id", runIDs[tenant]).Scan(&rows); err != nil {
				return err
			}
			if len(rows) != scenario.sources {
				return fmt.Errorf("missing durable jobs: %d", len(rows))
			}
			for _, row := range rows {
				if row.Status != "applied" || row.Summary == nil {
					return fmt.Errorf("job not applied: status=%s error=%s", row.Status, row.ErrorMessage)
				}
				queues = append(queues, row.Summary.Get("queueDelayMs").Int64())
			}
			count, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant}).Count()
			if err != nil {
				return err
			}
			if count != scenario.sources*scenario.users {
				return fmt.Errorf("employee count=%d", count)
			}
			depts, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant}).Count()
			if err == nil && depts != scenario.sources*3 {
				return fmt.Errorf("department count=%d", depts)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	percentile := func(values []int64, n int) int64 {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		return values[(len(values)*n+99)/100-1]
	}
	report.QueueP50MS, report.QueueP95MS, report.QueueMaxMS = percentile(queues, 50), percentile(queues, 95), percentile(queues, 100)
	report.CompletionP95MS = percentile(completions, 95)
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("identity_capacity %s", raw)
	if output := os.Getenv("VOGO_CAPACITY_REPORT_DIR"); output != "" {
		if err := os.MkdirAll(output, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(output, scenario.name+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func seedIdentityCapacity(t *testing.T, ctx context.Context, scenario identityCapacityScenario) ([]string, map[int64]time.Duration, map[string][]int64) {
	t.Helper()
	var tenants []string
	delays, runs := map[int64]time.Duration{}, map[string][]int64{}
	for i := 0; i < scenario.tenants; i++ {
		tenant := fmt.Sprintf("cap_%d", utility.GenID())
		tenants = append(tenants, tenant)
		if _, err := dbmodel.Public(ctx, dao.Tenant).Data(do.Tenant{Id: tenant, Name: "同步容量测试", SchemaMode: "shared", SchemaName: "shared", Status: 1}).Insert(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cleanup := context.Background()
			err := tenancy.Service().WithTenantContext(cleanup, tenant, func(ctx context.Context, tx gdb.TX) error {
				// All tables are fixed fixture-owned relationships, in child-first order.
				for _, table := range []string{"admin_employee_department", "admin_external_identity", "admin_employee", "admin_identity_org_unit", "admin_identity_sync_item", "admin_identity_sync_run", "admin_identity_source", "admin_dept"} {
					if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := dbmodel.Public(cleanup, dao.Tenant).Where(do.Tenant{Id: tenant}).Delete(); err != nil {
				t.Error(err)
			}
		})
		for j := 0; j < scenario.sources; j++ {
			id := utility.GenID()
			delays[id] = scenario.fastDelay
			if scenario.slowEvery > 0 && i%scenario.slowEvery == 0 && j < 2 {
				delays[id] = scenario.slowDelay
			}
			child := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant})
			cfg, err := identityJSON(child, tenant, id, IdentityConfigPurpose, directory.Config{Kind: "ldap", Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}})
			if err != nil {
				t.Fatal(err)
			}
			err = tenancy.Service().WithTenantContext(child, tenant, func(ctx context.Context, tx gdb.TX) error {
				if _, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: tenant, Name: fmt.Sprintf("来源-%d", j), Kind: "ldap", Status: 1, Version: 1, StaleSeconds: 60, Settings: cfg, NextSyncAt: gtime.New(time.Now().Add(time.Hour))}).Insert(); err != nil {
					return err
				}
				// Model a previously approved empty directory. Scheduled refreshes
				// still run all production approval/version/revocation checks.
				if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: utility.GenID(), TenantId: tenant, SourceId: id, SourceVersion: 1, Mode: "preview", Status: "applied", FinishedAt: gtime.Now()}).Insert(); err != nil {
					return err
				}
				runID, err := enqueueIdentitySyncTx(ctx, tx, entity.AdminIdentitySource{Id: id, TenantId: tenant, Version: 1, Kind: "ldap"}, "scheduled")
				if err == nil {
					runs[tenant] = append(runs[tenant], runID)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return tenants, delays, runs
}
