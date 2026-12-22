import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import StorageConfigPage from '../index.vue';

const api = vi.hoisted(() => ({
  default: vi.fn(),
  delete: vi.fn(),
  edit: vi.fn(),
  list: vi.fn(),
  migrate: vi.fn(),
  migrations: vi.fn(),
  test: vi.fn(),
  usage: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/system/storage-config', () => ({
  deleteStorageConfigApi: api.delete,
  createStorageConfigApi: api.edit,
  updateStorageConfigApi: api.edit,
  getStorageConfigListApi: api.list,
  getStorageConfigUsageApi: api.usage,
  getStorageMigrationsApi: api.migrations,
  migrateStorageConfigApi: api.migrate,
  setDefaultStorageConfigApi: api.default,
  testStorageConfigApi: api.test,
}));

const local = {
  accessKey: '',
  bucket: '',
  driver: 'local',
  endpoint: '',
  hasSecret: false,
  id: '1',
  inUse: true,
  isDefault: true,
  localPath: './resource/upload',
  name: '本地存储',
  publicBaseUrl: '',
  region: '',
  remark: '',
  status: 1,
  updatedAt: '',
};
const s3 = {
  ...local,
  bucket: 'files',
  driver: 's3',
  endpoint: 'https://s3.example.com',
  hasSecret: true,
  id: '2',
  inUse: false,
  isDefault: false,
  localPath: '',
  name: 'S3',
  region: 'us-east-1',
};

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  if (!api.usage.getMockImplementation()) api.usage.mockResolvedValue({ items: [] });
  if (!api.migrations.getMockImplementation()) api.migrations.mockResolvedValue({ items: [] });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(StorageConfigPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowButtons(rowIndex: number) {
  const row = document.querySelectorAll('.ant-table-tbody tr.ant-table-row')[rowIndex]!;
  return [...row.querySelectorAll<HTMLButtonElement>('button')].map((button) => ({
    button,
    text: button.textContent?.trim(),
  }));
}

async function openMore(rowIndex: number) {
  rowButtons(rowIndex)
    .find((item) => item.text === 'common.more')!
    .button.click();
  await flush();
  return [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].map((button) => ({
    button,
    text: button.textContent?.trim(),
  }));
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('storage config', () => {
  it('protects the default and used configs from deletion', async () => {
    api.list.mockResolvedValue({ items: [local, s3] });
    await mountPage();
    expect(document.body.textContent).toContain('system.texts.defaultStorage');
    expect(rowButtons(0).map((item) => item.text)).not.toContain('system.texts.delete');
    const more = await openMore(1);
    expect(more.map((item) => item.text)).toContain('system.texts.delete');
  });

  it('tests connectivity and sets the default', async () => {
    api.list.mockResolvedValue({ items: [local, s3] });
    api.test.mockResolvedValue({});
    api.default.mockResolvedValue({});
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountPage();
    rowButtons(1)
      .find((item) => item.text === 'system.texts.testConnectivity')!
      .button.click();
    await flush();
    expect(api.test).toHaveBeenCalledWith('2');
    const more = await openMore(1);
    more.find((item) => item.text === 'system.texts.setAsDefault')!.button.click();
    await flush();
    expect(api.default).toHaveBeenCalledWith('2');
  });

  // 腾讯云 COS 显示厂商名和填写提示（地域地址不带桶名、带 APPID 的桶名），而且必须填 Region，不能用默认的 us-east-1。
  it('guides COS settings and requires its region', async () => {
    const cos = {
      ...s3,
      bucket: 'files-1250000000',
      driver: 'cos',
      endpoint: 'https://cos.ap-guangzhou.myqcloud.com',
      id: '3',
      inUse: false,
      region: '',
    };
    api.list.mockResolvedValue({ items: [local, cos] });
    await mountPage();
    expect(document.querySelector('.ant-table-tbody')?.textContent).toContain(
      'system.texts.storageDriverCos',
    );
    rowButtons(1)
      .find((item) => item.text === 'system.texts.edit')!
      .button.click();
    await flush();
    const modal = document.querySelector('.ant-drawer-body')!;
    expect(modal.textContent).toContain('system.texts.cosEndpointHint');
    expect(modal.textContent).toContain('system.texts.cosBucketHint');
    expect(modal.querySelector('input[placeholder="ap-guangzhou"]')).not.toBeNull();
    [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')].at(-1)!.click();
    await flush();
    expect(api.edit).not.toHaveBeenCalled();
    expect(modal.textContent).toContain('system.texts.enterARegion');
  });

  it('keeps the saved secret when editing without a new one', async () => {
    api.list.mockResolvedValue({ items: [local, s3] });
    api.edit.mockResolvedValue({ id: '2' });
    await mountPage();
    rowButtons(1)
      .find((item) => item.text === 'system.texts.edit')!
      .button.click();
    await flush();
    [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')].at(-1)!.click();
    await flush();
    expect(api.edit).toHaveBeenCalledWith(
      expect.objectContaining({ bucket: 'files', driver: 's3', id: '2', secretKey: '' }),
    );
  });
});
