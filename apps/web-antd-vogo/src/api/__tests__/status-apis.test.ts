import { afterEach, describe, expect, it, vi } from 'vitest';

import { setAgentConfigurationStatusApi } from '#/api/agent-manager';
import { setCmsArticleStatusApi } from '#/api/cms/cms';
import { setCmsDocumentCategoryStatusApi, setCmsDocumentStatusApi } from '#/api/cms/document';
import { setConfigAppStatusApi, setConfigItemStatusApi } from '#/api/config-center';
import { cancelAlertEventApi, setTaskAgentConfigurationStatusApi } from '#/api/job-center';
import {
  setMemberGroupStatusApi,
  setMemberLevelStatusApi,
  setMemberMenuStatusApi,
  setMemberNoticeStatusApi,
} from '#/api/member/member';
import { silenceAlertRuleApi } from '#/api/monitor/operations';
import { dismissInboxItemApi, setNoticeStatusApi } from '#/api/notification-center/notice';
import { setDeptStatusApi } from '#/api/system/dept';
import { setMenuStatusApi } from '#/api/system/menu';
import { cancelExportTaskApi, cancelQueueItemApi } from '#/api/system/operations';

const client = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(async () => ({})) }));
vi.mock('#/api/request', () => ({ apiBaseURL: '/api/v1', requestClient: client }));
vi.mock('@vben/preferences', () => ({ preferences: {} }));
vi.mock('@vben/stores', () => ({ useAccessStore: vi.fn() }));

const ids = ['7', '8'];

afterEach(() => {
  vi.clearAllMocks();
});

// 列表里的状态开关只改状态：调用专门的状态接口，只带 ID 和新状态，不复用整行保存接口。
describe('dedicated status APIs', () => {
  it.each([
    [
      'articles',
      () => setCmsArticleStatusApi(ids, 1),
      '/admin/cms/article/status',
      { ids, status: 1 },
    ],
    [
      'documents',
      () => setCmsDocumentStatusApi(ids, 2),
      '/admin/cms/doc/status',
      { ids, status: 2 },
    ],
    ['announcements', () => setNoticeStatusApi(ids, 2), '/admin/notice/status', { ids, status: 2 }],
    [
      'member notices',
      () => setMemberNoticeStatusApi(ids, 2),
      '/admin/member/notice/status',
      { ids, status: 2 },
    ],
    [
      'agent configurations',
      () => setAgentConfigurationStatusApi(ids, false),
      '/admin/agent-manager/configurations/status',
      { enabled: false, ids },
    ],
    [
      'document categories',
      () => setCmsDocumentCategoryStatusApi(ids, 2),
      '/admin/cms/doc/category/status',
      { ids, status: 2 },
    ],
    [
      'config apps',
      () => setConfigAppStatusApi(ids, 1),
      '/admin/config-center/apps/status',
      { ids, status: 1 },
    ],
    [
      'config items',
      () => setConfigItemStatusApi(ids, 2),
      '/admin/config-center/items/status',
      { ids, status: 2 },
    ],
    [
      'task agent configurations',
      () => setTaskAgentConfigurationStatusApi(ids, true),
      '/admin/job-center/agent-configurations/status',
      { enabled: true, ids },
    ],
    [
      'member groups',
      () => setMemberGroupStatusApi(ids, 2),
      '/admin/member/group/status',
      { ids, status: 2 },
    ],
    [
      'member levels',
      () => setMemberLevelStatusApi(ids, 1),
      '/admin/member/level/status',
      { ids, status: 1 },
    ],
    [
      'member menus',
      () => setMemberMenuStatusApi(ids, 2),
      '/admin/member/menu/status',
      { ids, status: 2 },
    ],
    ['departments', () => setDeptStatusApi(ids, 2), '/admin/dept/status', { ids, status: 2 }],
    ['menus', () => setMenuStatusApi(ids, 1), '/admin/menu/status', { ids, status: 1 }],
  ])('posts only the ids and new status of %s', async (_, change, url, body) => {
    await change();

    expect(client.post).toHaveBeenCalledExactlyOnceWith(url, body);
    expect(client.get).not.toHaveBeenCalled();
  });
});

it.each([
  [() => dismissInboxItemApi(ids), '/admin/notice/inbox/dismiss', { ids }],
  [() => silenceAlertRuleApi(ids), '/admin/monitor/alert-rules/silence', { ids, until: '' }],
  [
    () => cancelAlertEventApi(['7'], true),
    '/admin/job-center/alert-events/cancel',
    { ids: ['7'], pendingOnly: true },
  ],
  [
    () => cancelQueueItemApi('export_task', ids, true),
    '/admin/queue/cancel',
    { ids, queue: 'export_task', pendingOnly: true },
  ],
  [
    () => cancelExportTaskApi(['9'], true),
    '/admin/export-task/cancel',
    { ids: ['9'], pendingOnly: true },
  ],
  [
    () => cancelQueueItemApi('export_task', ['8']),
    '/admin/queue/cancel',
    { ids: ['8'], queue: 'export_task', pendingOnly: false },
  ],
])('submits the selected scope for %s', async (send, url, body) => {
  await send();
  expect(client.post).toHaveBeenCalledExactlyOnceWith(url, body);
});
