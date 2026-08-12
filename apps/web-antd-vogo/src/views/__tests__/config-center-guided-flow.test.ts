import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function sourcePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readPageSource() {
  return readFileSync(sourcePath('../config-center/config/index.vue'), 'utf8');
}

function readRouteSource() {
  return readFileSync(sourcePath('../../router/routes/modules/config-center.ts'), 'utf8');
}

describe('config center guided creation flow', () => {
  it('starts from an explicit application catalog', () => {
    const pageSource = readPageSource();

    expect(pageSource).toContain('class="app-catalog"');
    expect(pageSource).toContain('配置应用');
    expect(pageSource).toContain('新建应用');
    expect(pageSource).toContain('进入配置');
    expect(pageSource).not.toContain('selectedAppId.value = apps.value[0]?.id');
    expect(pageSource).toContain('route.query.appId');
    expect(pageSource).toContain('watch(routeAppId, syncWorkspaceFromRoute)');
    expect(pageSource).toContain(':custom-row="appRowProps"');
    expect(pageSource).toContain('@click.stop="enterApp(record)"');
  });

  it('uses one tab while route state distinguishes the application workspace', () => {
    const routeSource = readRouteSource();

    expect(routeSource).toContain('fullPathKey: false');
  });

  it('keeps application context separate from namespace editing', () => {
    const pageSource = readPageSource();

    expect(pageSource).toContain('返回应用列表');
    expect(pageSource).toContain('环境与集群');
    expect(pageSource).toContain('新建命名空间');
    expect(pageSource).toContain('新建第一个命名空间');
    expect(pageSource).toContain('添加第一条配置');
    expect(pageSource).toContain('class="delete-namespace-action"');
    expect(pageSource).toContain('本地同名配置会覆盖共享配置');
    expect(pageSource).not.toContain('>资源</a-button');
  });

  it('synchronizes a namespace draft to matching environments without auto publishing', () => {
    const pageSource = readPageSource();

    expect(pageSource).toContain('同步到环境');
    expect(pageSource).toContain('只写入目标环境草稿，不会自动发布');
    expect(pageSource).toContain('覆盖目标环境中的同名配置');
    expect(pageSource).toContain('getConfigItemSyncTargetsApi');
    expect(pageSource).toContain('syncConfigItemsApi');
    expect(pageSource).toContain('targetClusterIds');
    expect(pageSource).toContain("maxHeight: 'calc(100vh - 240px)'");
  });
});
