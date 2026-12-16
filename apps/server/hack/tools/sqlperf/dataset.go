package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/lib/pq"
)

// 大库装好后保留复用（装一次 1000 万档要 20 分钟上下）：prepare 在大库里记下装数的档位和数据版本（初始化 SQL 加 profile.yaml
// 的摘要），下次档位和版本都对得上就直接复用；对不上时要求 -force 重装，免得拿旧结构的库测新代码。会改动数据的步骤
// （scenario）在大库的临时副本上跑，大库本身只做只读和回滚的测量。
const datasetTable = "sqlperf_seed.dataset"

// datasetFiles 是决定大库数据长什么样的文件：初始化 SQL（和 initDatabase 的顺序一致）。profile.yaml 另算。
var datasetFiles = []string{"public.sql", "tenant_partitions.sql", "shared.sql", "roles.sql", "devtool.sql", "test-data.sql"}

type datasetMark struct {
	N       int64
	Version string
}

// datasetVersion 是初始化 SQL 和 profile.yaml 的摘要，任何一个变了，大库就要重装。
func datasetVersion(opt options) (string, error) {
	sum := sha256.New()
	paths := make([]string, 0, len(datasetFiles)+1)
	for _, file := range datasetFiles {
		paths = append(paths, opt.sqlDir+"/"+file)
	}
	for _, path := range append(paths, opt.profile) {
		body, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		sum.Write(body)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// databaseExists 判断库在不在。
func databaseExists(ctx context.Context, opt options, name string) (bool, error) {
	admin, err := openDB(opt, "postgres", 1)
	if err != nil {
		return false, err
	}
	defer admin.Close()
	var exists bool
	err = admin.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists)
	return exists, err
}

// readDatasetMark 读大库的装数记录；库是半截装的（没有记录表或没有记录）时返回 nil。
func readDatasetMark(ctx context.Context, db *sql.DB) (*datasetMark, error) {
	var mark datasetMark
	err := db.QueryRowContext(ctx, "SELECT n, version FROM "+datasetTable+" LIMIT 1").Scan(&mark.N, &mark.Version)
	var pqErr *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.As(err, &pqErr) && (pqErr.Code == "42P01" || pqErr.Code == "3F000"):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &mark, nil
}

// writeDatasetMark 在装完数以后记下档位和数据版本。
func writeDatasetMark(ctx context.Context, db *sql.DB, mark datasetMark) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+datasetTable+` (n bigint NOT NULL, version text NOT NULL,
		loaded_at timestamptz NOT NULL DEFAULT now());
		DELETE FROM `+datasetTable+`;`)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO "+datasetTable+" (n, version) VALUES ($1, $2)", mark.N, mark.Version)
	return err
}

// reuseBigDB 判断能不能复用已装好的大库：能复用返回 true；库在但对不上时返回说明怎么办的错误。
// adopt 为 true 时，给装好但还没有记录的大库补记（只认 prepare.json 里档位相同的那次装数）。
func reuseBigDB(ctx context.Context, opt options, n int64, version string, adopt bool) (bool, error) {
	exists, err := databaseExists(ctx, opt, bigDB)
	if err != nil || !exists {
		return false, err
	}
	db, err := openDB(opt, bigDB, 1)
	if err != nil {
		return false, err
	}
	defer db.Close()
	mark, err := readDatasetMark(ctx, db)
	if err != nil {
		return false, err
	}
	switch {
	case mark == nil && adopt:
		var last prepareResult
		if err = readJSON(opt.path("prepare.json"), &last); err != nil || last.N != n {
			return false, fmt.Errorf("补记要 prepare.json 里有同档位（N=%d）的装数记录", n)
		}
		return true, writeDatasetMark(ctx, db, datasetMark{N: n, Version: version})
	case mark == nil:
		return false, fmt.Errorf("%s 在但没有装数记录（可能装到一半）：确认是完整装好的用 -adopt 补记，否则加 -force 重装", bigDB)
	case mark.N != n:
		return false, fmt.Errorf("%s 是按 N=%d 装的，要测 N=%d 加 -force 重装", bigDB, mark.N, n)
	case mark.Version != version:
		return false, fmt.Errorf("%s 装数以后初始化 SQL 或 profile.yaml 改过，旧结构测不了新代码：加 -force 重装", bigDB)
	}
	return true, nil
}

// bigDBCheckFailed 是 requireCurrentBigDB 报错的开头，说明是开工前的核对没过、这一步什么都还没做。
const bigDBCheckFailed = "开工前核对大库"

// requireCurrentBigDB 在 check、bench、scenario 开工前核对大库是按现在的初始化 SQL 和 profile.yaml 装的（2026-12-16 维护人定）。
// 只有 prepare 会比版本，跳过它单跑这几步时，SQL 在旧结构上执行会报缺表、缺列，报告里多出一批看着像代码问题的红项，新加的
// 查询也测不到；所以对不上时先停下，说明要先跑 prepare。
func requireCurrentBigDB(ctx context.Context, opt options) error {
	version, err := datasetVersion(opt)
	if err != nil {
		return fmt.Errorf("%s：%w", bigDBCheckFailed, err)
	}
	exists, err := databaseExists(ctx, opt, bigDB)
	if err != nil {
		return fmt.Errorf("%s：%w", bigDBCheckFailed, err)
	}
	var mark *datasetMark
	if exists {
		db, err := openDB(opt, bigDB, 1)
		if err != nil {
			return fmt.Errorf("%s：%w", bigDBCheckFailed, err)
		}
		defer db.Close()
		if mark, err = readDatasetMark(ctx, db); err != nil {
			return fmt.Errorf("%s：%w", bigDBCheckFailed, err)
		}
	}
	if err := checkDatasetMark(mark, version); err != nil {
		return fmt.Errorf("%s：%w", bigDBCheckFailed, err)
	}
	return nil
}

// checkDatasetMark 判断装数记录能不能用来测现在的代码：没有记录（没装、装到一半）或版本对不上都不行。
func checkDatasetMark(mark *datasetMark, version string) error {
	switch {
	case mark == nil:
		return fmt.Errorf("%s 不在或没有装数记录（可能装到一半）：先跑 sqlperf.sh tool prepare", bigDB)
	case mark.Version != version:
		return fmt.Errorf("%s 装数以后初始化 SQL 或 profile.yaml 改过，旧结构测不了新代码：先跑 sqlperf.sh tool prepare"+
			"（只差不影响数据的结构、已在大库上照样补好并核对过的用 -remark 记版本，否则 -force 重装）", bigDB)
	}
	return nil
}

// scenarioDB 是场景测试用的大库副本：保留期清理会删行、维护会加列加索引、最后还会清除大租户，都在副本上做，大库保持原样。
const scenarioDB = "vogo_deleted_test_sqlperf_scenario"

// cloneBigDB 按大库复制出场景测试的副本（CREATE DATABASE ... TEMPLATE，复制期间大库不能有别的连接），返回删副本的函数。
func cloneBigDB(ctx context.Context, opt options) (func(), error) {
	if err := dropDatabase(ctx, opt, scenarioDB); err != nil {
		return nil, err
	}
	logf("复制 %s 到 %s（场景测试会改数据，在副本上跑）", bigDB, scenarioDB)
	statement := fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", pq.QuoteIdentifier(scenarioDB), pq.QuoteIdentifier(bigDB))
	if err := adminExec(ctx, opt, statement); err != nil {
		return nil, err
	}
	return func() {
		if err := dropDatabase(context.WithoutCancel(ctx), opt, scenarioDB); err != nil {
			logf("删场景测试副本 %s 失败：%v", scenarioDB, err)
		}
	}, nil
}

// remarkBigDB 把大库装数记录的版本改成当前版本：只在初始化 SQL 的改动不影响已装的数据（例如加索引）、并且已经在大库上
// 照样建好时用，由操作的人担保两边一致。档位对不上或大库没有装数记录时拒绝。
func remarkBigDB(ctx context.Context, opt options, n int64, version string) error {
	db, err := openDB(opt, bigDB, 1)
	if err != nil {
		return err
	}
	defer db.Close()
	mark, err := readDatasetMark(ctx, db)
	if err != nil {
		return err
	}
	if mark == nil || mark.N != n {
		return fmt.Errorf("%s 没有 N=%d 的装数记录，不能改版本", bigDB, n)
	}
	if err = writeDatasetMark(ctx, db, datasetMark{N: n, Version: version}); err == nil {
		logf("%s 的装数记录改成当前初始化 SQL 的版本", bigDB)
	}
	return err
}
