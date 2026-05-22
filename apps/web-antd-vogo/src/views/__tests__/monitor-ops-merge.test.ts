import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function routePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), "utf8");
}

describe("system ops menu merge", () => {
  it("moves ops child pages into system management and removes ops overview", () => {
    const memberSource = readSource("../../router/routes/modules/member.ts");
    const cmsSource = readSource("../../router/routes/modules/cms.ts");
    const systemSource = readSource("../../router/routes/modules/system.ts");
    const monitorSource = readSource("../../router/routes/modules/monitor.ts");
    const tenantSource = readSource("../../router/routes/modules/tenant.ts");
    const devSource = readSource("../../router/routes/modules/dev.ts");
    const dataIntegrationSource = readSource("../../router/routes/modules/data-integration.ts");
    const strategySource = readSource("../../router/routes/modules/strategy.ts");
    const systemStatusApiSource = readSource("../../api/system/status.ts");

    expect(systemSource).toContain("order: 1");
    expect(monitorSource).toContain("order: 2");
    expect(tenantSource).toContain("order: 3");
    expect(memberSource).toContain("order: 4");
    expect(cmsSource).toContain("order: 5");
    expect(devSource).toContain("order: 6");
    expect(dataIntegrationSource).toContain("order: 7");
    expect(strategySource).toContain("order: 8");
    expect(systemSource).toContain('title: "系统管理"');
    expect(systemSource).toContain('name: "MenuManagement"');
    expect(systemSource).toContain('path: "/system/menu"');
    expect(systemSource).toContain('title: "菜单管理"');
    expect(systemSource).toContain('path: "/system/cron-log"');
    expect(systemSource).toContain('path: "/system/migration"');
    expect(systemSource).toContain('path: "/system/storage"');
    expect(systemSource).toContain("#/views/system/cron-log/index.vue");
    expect(systemSource).toContain("#/views/system/migration/index.vue");
    expect(systemSource).toContain("#/views/system/storage/index.vue");
    expect(systemSource).toContain('title: "任务日志"');
    expect(systemSource).toContain('title: "迁移状态"');
    expect(systemSource).toContain('title: "存储状态"');
    expect(systemSource).toContain('name: "SystemCronLog"');
    expect(systemSource).toContain('name: "SystemMigration"');
    expect(systemSource).toContain('name: "SystemStorage"');
    expect(systemSource).not.toContain("运维总览");

    expect(monitorSource).toContain('title: "系统监控"');
    expect(monitorSource).not.toContain("运维总览");
    expect(monitorSource).not.toContain('path: "/monitor/cron-log"');
    expect(monitorSource).not.toContain('path: "/monitor/migration"');
    expect(monitorSource).not.toContain('path: "/monitor/storage"');
    expect(monitorSource).not.toContain("#/views/monitor/cron-log");
    expect(monitorSource).not.toContain("#/views/monitor/migration");
    expect(monitorSource).not.toContain("#/views/monitor/storage");
    expect(monitorSource).not.toContain("#/views/ops");
    expect(monitorSource).not.toContain('title: "运维管理"');

    expect(existsSync(routePath("../../router/routes/modules/ops.ts"))).toBe(false);
    expect(existsSync(routePath("../../api/ops/ops.ts"))).toBe(false);
    expect(existsSync(routePath("../../api/monitor/ops.ts"))).toBe(false);
    expect(existsSync(routePath("../../api/system/ops.ts"))).toBe(false);
    expect(existsSync(routePath("../../views/monitor/overview/index.vue"))).toBe(false);
    expect(existsSync(routePath("../../views/system/cron-log/index.vue"))).toBe(true);
    expect(existsSync(routePath("../../views/system/migration/index.vue"))).toBe(true);
    expect(existsSync(routePath("../../views/system/storage/index.vue"))).toBe(true);

    expect(systemStatusApiSource).toContain('"/admin/system/cron-log/list"');
    expect(systemStatusApiSource).toContain('"/admin/system/migration/list"');
    expect(systemStatusApiSource).toContain('"/admin/system/storage"');
    expect(systemStatusApiSource).not.toContain('"/admin/monitor/cron-log/list"');
    expect(systemStatusApiSource).not.toContain('"/admin/monitor/migration/list"');
    expect(systemStatusApiSource).not.toContain('"/admin/monitor/storage"');
    expect(systemStatusApiSource).not.toContain('"/admin/monitor/overview"');
    expect(systemStatusApiSource).not.toContain('"/admin/monitor/health"');
    expect(systemStatusApiSource).not.toContain('"/admin/ops');
  });
});
