import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('P0/P1 management closure', () => {
  it('uses the real inbox instead of demo notifications', () => {
    const source = readSource('../../layouts/basic.vue');
    const inboxPage = readSource('../_core/inbox/index.vue');

    expect(source).toContain('getInboxApi');
    expect(source).toContain('subscribeInboxApi');
    expect(source).not.toContain('avatar.vercel.sh');
    expect(source).not.toContain('跳转Workspace示例');
    expect(inboxPage).toContain("const inboxFilter = ref<'all' | 'unread'>('all')");
    expect(inboxPage).toContain("{ label: $t('core.inbox.all'), value: 'all' }");
    expect(inboxPage).not.toContain("{ label: '全部', value: false }");
  });

  it('handles logout events emitted by the header layout', () => {
    const source = readSource('../../layouts/basic.vue');
    const rootLayoutTag = source.match(/<BasicLayout[\s\S]*?>/)?.[0] || '';

    expect(rootLayoutTag).toContain('@logout="handleLogout"');
  });

  it('removes unsupported authentication and workspace routes', () => {
    const coreRoutes = readSource('../../router/routes/core.ts');
    const dashboardRoutes = readSource('../../router/routes/modules/dashboard.ts');

    expect(coreRoutes).not.toContain('CodeLogin');
    expect(coreRoutes).not.toContain('QrCodeLogin');
    expect(coreRoutes).not.toContain('ForgetPassword');
    expect(coreRoutes).not.toContain('Register');
    expect(dashboardRoutes).not.toContain('Workspace');
  });

  it('connects profile settings to backend APIs', () => {
    const basic = readSource('../_core/profile/base-setting.vue');
    const notifications = readSource('../_core/profile/notification-setting.vue');

    expect(basic).toContain('updateCurrentUserProfileApi');
    expect(basic).not.toContain('MOCK_ROLES_OPTIONS');
    expect(notifications).toContain('getNotificationPreferencesApi');
    expect(notifications).toContain('updateNotificationPreferencesApi');
  });

  it('registers authenticated utility pages independently of backend menus', () => {
    const routeIndex = readSource('../../router/routes/index.ts');
    const utilityRoutes = readSource('../../router/routes/modules/vben.ts');

    expect(routeIndex).toContain('protectedRouteFiles');
    expect(routeIndex).toContain('protectedRouteNames');
    expect(routeIndex).toContain('rootRoute.children');
    expect(utilityRoutes).toContain("path: '/profile'");
    expect(utilityRoutes).toContain("path: '/inbox'");
  });

  it('keeps monitor memory contract in bytes', () => {
    const source = readSource('../monitor/server/index.vue');

    expect(source).toContain('formatBytes');
    expect(source).not.toContain('function formatMemory');
  });

  it('supports user and member CSV operations without hard-coded reset passwords', () => {
    const userPage = readSource('../system/user/index.vue');
    const userApi = readSource('../../api/system/user.ts');
    const memberPage = readSource('../member/list/index.vue');
    const memberApi = readSource('../../api/member/member.ts');

    expect(userApi).not.toContain('exportUsersApi');
    expect(userApi).toContain('importUsersApi');
    expect(memberApi).not.toContain('exportMembersApi');
    expect(memberApi).toContain('importMembersApi');
    expect(userPage).toContain("createExportTaskApi('user'");
    expect(memberPage).toContain("createExportTaskApi('member'");
    expect(userPage).toContain('a-upload');
    expect(memberPage).toContain('a-upload');
    expect(userPage).not.toContain('resetUserPasswordApi(record.id, "123456")');
    expect(memberPage).not.toContain('resetMemberPasswordApi(record.id, "123456")');
  });
});
