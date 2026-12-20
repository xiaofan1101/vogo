import type { Slots } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import Antd, { message, Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { StepUpInterrupted } from '#/utils/response-error-code';

import IdentityPage from '../index.vue';

const api = vi.hoisted(() => ({
  accounts: vi.fn(),
  apply: vi.fn(),
  metadata: vi.fn(),
  bind: vi.fn(),
  preview: vi.fn(),
  detail: vi.fn(async (id: string) => source(id)),
  items: vi.fn(),
  list: vi.fn(async () => ({ items: [source('A'), source('B')], total: 2 })),
  runs: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  test: vi.fn(),
  users: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-dict-options', () => ({ useDictOptions: () => ref([]) }));
vi.mock('#/composables/use-list-query', () => ({
  useListQuery: () => ({ applied: ref({ keyword: '' }) }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: (_: unknown, { slots }: { slots: Slots }) =>
    h('main', [slots.extra?.(), slots.default?.()]),
}));
vi.mock('#/api/system/role', () => ({ getRoleListApi: async () => ({ items: [] }) }));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.users }));
vi.mock('#/api/system/identity-source', () => ({
  applyIdentitySyncApi: api.apply,
  bindIdentityAccountApi: api.bind,
  previewIdentitySourceApi: api.preview,
  getIdentityAccountsApi: api.accounts,
  getIdentityItemsApi: api.items,
  getIdentityMetadataApi: api.metadata,
  getIdentityRunsApi: api.runs,
  getIdentitySourceApi: api.detail,
  getIdentitySourcesApi: api.list,
  createIdentitySourceApi: api.create,
  updateIdentitySourceApi: api.update,
  testIdentitySourceApi: api.test,
}));
vi.mock('../../dept/employees.vue', () => ({ default: () => null }));
vi.mock('../organization-fields.vue', () => ({ default: () => null }));
vi.mock('../federation-fields.vue', () => ({ default: () => null }));

function source(id: string) {
  return {
    id,
    version: 1,
    kind: id === 'A' ? 'ldap' : 'wecom',
    name: id,
    config: { rootIds: [], allowedGroups: [] },
    mappings: [],
  };
}
function page(id: string) {
  return {
    items: [
      { id, sourceId: id, mode: id, username: id, realName: id, status: 'ready', summary: {} },
    ],
    total: 1,
  };
}

let unmount: () => void;

async function flush() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

async function mount() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(IdentityPage);
  app.use(Antd);
  app.mount(host);
  unmount = () => {
    if (host.isConnected) {
      app.unmount();
      host.remove();
    }
  };
  await flush();
}

async function click(label: string, index = 0) {
  const buttons = [...document.querySelectorAll<HTMLElement>('button, .ant-tabs-tab-btn')];
  const button = buttons.filter((item) => item.textContent?.trim() === `identity.${label}`)[index];
  if (!button) throw new Error(`Missing ${label}`);
  button.click();
  await flush();
}

async function typeInto(selector: string, value: string) {
  const input = document.querySelector<HTMLInputElement>(selector)!;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

afterEach(() => {
  unmount();
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

describe('identity source records', () => {
  it('names the metadata download after the source that was requested', async () => {
    api.detail.mockImplementation(async (id) => ({ ...source(id), kind: 'saml' }));
    const pending = Promise.withResolvers<{ xml: string }>();
    api.metadata.mockReturnValueOnce(pending.promise);
    const files: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      files.push(this.download);
    });
    await mount();
    await click('configure');
    await click('samlMetadata');
    await click('close');
    await click('configure', 1);
    expect(api.metadata).toHaveBeenCalledExactlyOnceWith('A');
    pending.resolve({ xml: '<test />' });
    await flush();
    expect(files).toEqual(['saml-sp-A.xml']);
  });

  it.each([
    { pageFails: false, latestFails: true },
    { pageFails: true, latestFails: false },
    { pageFails: true, latestFails: true },
  ])(
    'keeps paging and task status independent on $pageFails / $latestFails failures',
    async ({ pageFails, latestFails }) => {
      const first = page('A');
      first.items[0]!.status = 'running';
      first.total = 41;
      const older = page('A');
      older.items[0]!.mode = 'older';
      older.total = 41;
      api.runs.mockResolvedValueOnce(first);
      if (pageFails) api.runs.mockRejectedValueOnce(new Error('page unavailable'));
      else api.runs.mockResolvedValueOnce(older);
      if (latestFails) api.runs.mockRejectedValueOnce(new Error('latest unavailable'));
      else api.runs.mockResolvedValueOnce(page('A'));
      await mount();
      await click('configure');
      await click('runs');
      const pane = document.querySelector<HTMLElement>('.ant-tabs-tabpane-active')!;
      pane.querySelector<HTMLElement>('.ant-pagination-item-2 a')!.click();
      await flush();
      expect(pane.querySelector('.ant-pagination-item-active')?.textContent).toBe(
        pageFails ? '1' : '2',
      );
      expect(pane.querySelector('.ant-table-tbody')?.textContent).toContain(
        pageFails ? 'identity.A' : 'identity.older',
      );
      expect(pane.querySelector<HTMLButtonElement>('.ant-btn-primary')?.disabled).toBe(latestFails);
    },
  );

  it('shows page data before a delayed latest lookup and ignores that lookup after paging again', async () => {
    const delayed = Promise.withResolvers<ReturnType<typeof page>>();
    const first = page('A');
    first.total = 41;
    first.items[0]!.status = 'queued';
    const older = page('A');
    older.total = 41;
    older.items[0]!.mode = 'older';
    api.runs
      .mockResolvedValueOnce(first)
      .mockResolvedValueOnce(older)
      .mockReturnValueOnce(delayed.promise)
      .mockResolvedValueOnce(first);
    await mount();
    await click('configure');
    await click('runs');
    const pane = document.querySelector<HTMLElement>('.ant-tabs-tabpane-active')!;
    pane.querySelector<HTMLElement>('.ant-pagination-item-2 a')!.click();
    await flush();
    expect(pane.querySelector('.ant-table-tbody')?.textContent).toContain('identity.older');
    pane.querySelector<HTMLElement>('.ant-pagination-item-1 a')!.click();
    await flush();
    delayed.resolve(page('A'));
    await flush();
    expect(pane.querySelector('.ant-table-tbody')?.textContent).toContain('identity.queued');
    expect(pane.querySelector<HTMLButtonElement>('.ant-btn-primary')?.disabled).toBe(true);
  });

  it('continues tracking a queued run when viewing older pages, until it finishes', async () => {
    const latest = page('A');
    latest.items[0]!.status = 'queued';
    latest.total = 21;
    const older = page('A');
    older.items[0]!.mode = 'old';
    older.total = 21;
    api.runs.mockImplementation(async ({ page: current }) => (current === 1 ? latest : older));
    await mount();
    await click('configure');
    await click('runs');
    const btn = () =>
      [...document.querySelectorAll('button')].find(
        (el) => el.textContent?.trim() === 'identity.preview',
      )!;
    expect(btn().disabled).toBe(true);
    const timers = vi.spyOn(globalThis, 'setTimeout');
    document
      .querySelector<HTMLElement>('.ant-tabs-tabpane-active .ant-pagination-item-2 a')!
      .click();
    await flush();
    await click('preview');
    expect(api.preview).not.toHaveBeenCalled();
    expect(btn().disabled).toBe(true);
    const poll = timers.mock.calls.find(([, delay]) => delay === 3000)?.[0];
    if (typeof poll !== 'function') throw new TypeError('polling stopped on page two');
    latest.items[0]!.status = 'ready';
    await poll();
    await flush();
    expect(btn().disabled).toBe(false);
    expect(
      document.querySelector('.ant-tabs-tabpane-active tr.ant-table-row')?.textContent,
    ).toContain('identity.old');
  });

  it('does not carry account filters into another source or its sync history', async () => {
    api.accounts.mockResolvedValue(page('A'));
    api.runs.mockResolvedValue(page('A'));
    await mount();
    await click('configure');
    await click('accounts');
    await typeInto('input[placeholder="identity.accountSearch"]', 'alice');
    await click('refresh');
    expect(api.accounts.mock.lastCall?.[0].keyword).toBe('alice');
    await click('runs');
    expect(api.runs.mock.lastCall?.[0].keyword).toBeUndefined();
    await click('close');
    await click('configure', 1);
    await click('accounts');
    expect(api.accounts.mock.lastCall?.[0]).toMatchObject({ sourceId: 'B', keyword: '' });
  });

  it('only blocks reopening the source being written until its latest version is available', async () => {
    const write = Promise.withResolvers<{ id: string }>();
    api.update.mockReturnValueOnce(write.promise).mockResolvedValueOnce({ id: 'A' });
    await mount();
    await click('configure');
    await click('save');
    await click('close');
    await click('configure');
    expect(api.detail).toHaveBeenCalledTimes(1);
    await click('configure', 1);
    expect(api.detail).toHaveBeenLastCalledWith('B');
    await click('close');
    api.detail.mockResolvedValue({ ...source('A'), version: 2 });
    write.resolve({ id: 'A' });
    await flush();
    await click('configure');
    await click('save');
    expect(api.update.mock.calls.map(([data]) => data.version)).toEqual([1, 2]);
  });

  it('reports a queued preview after switching sources without switching the new drawer tab', async () => {
    const queued = Promise.withResolvers<{ id: string }>();
    const success = vi.spyOn(message, 'success');
    api.runs.mockResolvedValue({ items: [], total: 0 });
    api.preview.mockReturnValueOnce(queued.promise);
    await mount();
    await click('configure');
    await click('runs');
    await click('preview');
    await click('close');
    await click('configure', 1);
    queued.resolve({ id: 'job-A' });
    await flush();
    expect(success).toHaveBeenCalledExactlyOnceWith('identity.previewQueued');
    expect(api.runs).toHaveBeenCalledTimes(1);
    expect(document.querySelector('.ant-tabs-tab-active')?.textContent).toContain('identity.base');
  });

  it('reports a completed preview without restarting polling after leaving the page', async () => {
    const queued = Promise.withResolvers<{ id: string }>();
    const success = vi.spyOn(message, 'success');
    api.runs.mockResolvedValue({ items: [], total: 0 });
    api.preview.mockReturnValueOnce(queued.promise);
    await mount();
    await click('configure');
    await click('runs');
    await click('preview');
    unmount();
    queued.resolve({ id: 'job-A' });
    await flush();
    expect(success).toHaveBeenCalledExactlyOnceWith('identity.previewQueued');
    expect(api.runs).toHaveBeenCalledTimes(1);
  });

  it('deduplicates preview submissions across drawer sessions and releases the lock on failure', async () => {
    const queued = Promise.withResolvers<{ id: string }>();
    api.runs.mockResolvedValue({ items: [], total: 0 });
    api.preview.mockReturnValueOnce(queued.promise).mockResolvedValue({ id: 'job-A' });
    await mount();
    await click('configure');
    await click('runs');
    await click('preview');
    await click('preview');
    await click('close');
    await click('configure');
    await click('runs');
    await click('preview');
    expect(api.preview).toHaveBeenCalledExactlyOnceWith('A');
    queued.reject(new Error('request failed'));
    await flush();
    await click('preview');
    expect(api.preview).toHaveBeenCalledTimes(2);
    expect(api.runs).toHaveBeenCalledTimes(3);
  });

  it('does not reload another source when an earlier apply completes', async () => {
    const pending = Promise.withResolvers<undefined>();
    api.runs.mockResolvedValue(page('A'));
    api.items.mockResolvedValue(page('A'));
    api.accounts.mockResolvedValue(page('B'));
    api.apply.mockReturnValueOnce(pending.promise);
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mount();
    await click('configure');
    await click('runs');
    await click('changes');
    document.querySelector<HTMLButtonElement>('.ant-modal .ant-btn-primary')!.click();
    const applying = confirm.mock.calls[0]![0].onOk?.();
    expect(api.apply).toHaveBeenCalledExactlyOnceWith('A');
    await click('close');
    await click('configure', 1);
    await click('accounts');
    pending.resolve(undefined);
    await applying;
    await flush();
    expect(api.accounts).toHaveBeenCalledOnce();
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('refreshes an open preview when polling changes its run from queued to ready', async () => {
    const queued = page('A');
    queued.items[0]!.status = 'queued';
    const changes = Promise.withResolvers<{
      items: { id: string; name: string }[];
      total: number;
    }>();
    api.runs.mockResolvedValueOnce(queued).mockResolvedValue(page('A'));
    api.items.mockResolvedValueOnce({ items: [], total: 0 }).mockReturnValueOnce(changes.promise);
    await mount();
    await click('configure');
    const timers = vi.spyOn(globalThis, 'setTimeout');
    await click('runs');
    await click('changes');
    expect(api.items).toHaveBeenCalledTimes(1);
    const poll = timers.mock.calls.find(([, delay]) => delay === 3000)?.[0];
    expect(poll).toBeTypeOf('function');
    if (typeof poll === 'function') await poll();
    await flush();
    const apply = () => document.querySelector<HTMLButtonElement>('.ant-modal .ant-btn-primary');
    expect(apply()?.disabled).toBe(true);
    expect(api.items).toHaveBeenCalledTimes(2);
    changes.resolve({ items: [{ id: '1', name: 'directory change' }], total: 1 });
    await flush();
    expect(document.querySelector('.ant-modal')?.textContent).toContain('directory change');
    expect(apply()?.disabled).toBe(false);
  });

  it('locks the submitted form until the saved detail arrives and allows closing', async () => {
    const write = Promise.withResolvers<{ id: string }>();
    const detail = Promise.withResolvers<ReturnType<typeof source>>();
    await mount();
    await click('configure');
    api.update.mockReturnValueOnce(write.promise);
    api.detail.mockReturnValueOnce(detail.promise);
    const name = () =>
      document.querySelector<HTMLInputElement>('.ant-drawer input[maxlength="64"]')!;
    expect(name().disabled).toBe(false);
    await click('save');
    expect(name().disabled).toBe(true);
    write.resolve({ id: 'A' });
    await flush();
    expect(name().disabled).toBe(true);
    detail.resolve(source('A'));
    await flush();
    expect(name().disabled).toBe(false);
    await click('close');
  });

  it('submits a new source through the create API without the draft id', async () => {
    api.create.mockResolvedValueOnce({ id: 'C' });
    await mount();
    await click('add');
    await typeInto('.ant-drawer .ant-tabs-tabpane-active input[maxlength="64"]', 'New source');
    await click('save');
    expect(api.update).not.toHaveBeenCalled();
    expect(api.create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ kind: 'ldap', name: 'New source' }),
    );
    expect(api.create.mock.calls[0]![0]).not.toHaveProperty('id');
    expect(api.detail).toHaveBeenLastCalledWith('C');
  });

  it('refreshes the list and closes the stale creation form if the detail read fails', async () => {
    const success = vi.spyOn(message, 'success');
    await mount();
    await click('add');
    api.create.mockResolvedValueOnce({ id: 'A' });
    api.detail.mockRejectedValueOnce(new Error('detail unavailable'));
    await click('save');
    expect(success).toHaveBeenCalledExactlyOnceWith('identity.saved');
    expect(api.list).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(document.querySelector('.ant-drawer-open')).toBeNull());
    await click('configure');
    api.update.mockResolvedValueOnce({ id: 'A' });
    await click('save');
    expect(api.create).toHaveBeenCalledOnce();
    expect(api.update).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ id: 'A' }));
  });

  it('keeps a later draft editable when the previous detail request fails', async () => {
    const pending = Promise.withResolvers<ReturnType<typeof source>>();
    await mount();
    await click('configure');
    api.update.mockResolvedValueOnce({ id: 'A' });
    api.detail.mockReturnValueOnce(pending.promise);
    await click('save');
    await click('close');
    await click('add');
    const name = '.ant-drawer .ant-tabs-tabpane-active input[maxlength="64"]';
    expect(document.querySelector<HTMLInputElement>(name)!.disabled).toBe(false);
    await typeInto(name, 'Next source');
    pending.reject(new Error('detail unavailable'));
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(document.querySelector<HTMLInputElement>(name)?.value).toBe('Next source');
    expect(document.querySelector('.ant-drawer-open')).not.toBeNull();
  });

  it.each(['save', 'detail'])(
    'reports the write immediately and keeps a new draft during the previous %s request',
    async (request) => {
      const success = vi.spyOn(message, 'success');
      const pending = Promise.withResolvers<ReturnType<typeof source>>();
      await mount();
      await click('configure');
      if (request === 'save') {
        api.update.mockReturnValueOnce(pending.promise);
      } else {
        api.update.mockResolvedValueOnce({ id: 'A' });
        api.detail.mockReturnValueOnce(pending.promise);
      }
      await click('save');
      expect(api.update).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ id: 'A' }));
      expect(api.detail).toHaveBeenCalledTimes(request === 'detail' ? 2 : 1);
      expect(success).toHaveBeenCalledTimes(request === 'detail' ? 1 : 0);
      await click('close');
      await click('add');
      const name = '.ant-drawer .ant-tabs-tabpane-active input[maxlength="64"]';
      await typeInto(name, 'New draft');
      pending.resolve(source('A'));
      await flush();
      expect(success).toHaveBeenCalledExactlyOnceWith('identity.saved');
      expect(api.list).toHaveBeenCalledTimes(2);
      expect(document.querySelector<HTMLInputElement>(name)?.value).toBe('New draft');
      api.create.mockResolvedValueOnce({ id: 'B' });
      await click('save');
      expect(api.update).toHaveBeenCalledOnce();
      expect(api.create).toHaveBeenCalledExactlyOnceWith(
        expect.objectContaining({ name: 'New draft' }),
      );
      expect(document.querySelector<HTMLInputElement>(name)?.value).toBe('B');
    },
  );

  it('does not report success if the operator cancels verification', async () => {
    const success = vi.spyOn(message, 'success');
    api.update.mockRejectedValueOnce(new StepUpInterrupted({}));
    await mount();
    await click('configure');
    await click('save');
    expect(api.update).toHaveBeenCalledTimes(1);
    expect(success).not.toHaveBeenCalled();
  });

  it('keeps feedback for a hidden connection test without clearing a later password', async () => {
    const result = Promise.withResolvers<{ message: string }>();
    const success = vi.spyOn(message, 'success');
    api.test.mockReturnValueOnce(result.promise);
    await mount();
    await click('configure', 1);
    await click('test');
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await vi.advanceTimersByTimeAsync(3000);
    vi.useRealTimers();
    const collapse = document.querySelector<HTMLButtonElement>('.ant-modal-footer button')!;
    expect(collapse.textContent).toBe('common.collapse');
    collapse.click();
    await flush();
    await click('close');
    await click('configure');
    await click('test');
    const password = '.ant-modal input[type="password"]';
    await typeInto(password, 'new-input');
    result.resolve({ message: 'B test passed' });
    await flush();
    expect(success).toHaveBeenCalledExactlyOnceWith('B test passed');
    expect(document.querySelector<HTMLInputElement>(password)?.value).toBe('new-input');
  });

  it('sends credentials only for LDAP and clears them between tests', async () => {
    api.test.mockResolvedValue({ message: 'ok' });
    await mount();
    await click('configure');
    await click('test');
    await typeInto('.ant-modal input', 'ldap-user');
    await typeInto('.ant-modal input[type="password"]', 'test-value');
    const confirm = async () => {
      document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
      await flush();
    };
    await confirm();
    expect(api.test).toHaveBeenCalledWith({
      id: 'A',
      username: 'ldap-user',
      password: 'test-value',
    });
    expect(
      document.querySelector<HTMLInputElement>('.ant-modal input[type="password"]')?.value,
    ).toBe('');
    document.querySelector<HTMLButtonElement>('.ant-modal-close')!.click();
    await flush();
    await click('close');
    await click('configure', 1);
    await click('test');
    expect(document.querySelector('.ant-modal input')).toBeNull();
    await confirm();
    expect(api.test).toHaveBeenLastCalledWith({ id: 'B' });
    document.querySelector<HTMLButtonElement>('.ant-modal-close')!.click();
    await flush();
    await click('close');
    await click('configure');
    await click('test');
    expect(document.querySelector<HTMLInputElement>('.ant-modal input')?.value).toBe('');
  });

  it.each(['runs', 'accounts'] as const)('discards late %s when switching sources', async (tab) => {
    const first = Promise.withResolvers<ReturnType<typeof page>>();
    api[tab].mockReturnValueOnce(first.promise).mockResolvedValueOnce(page('B'));
    await mount();
    await click('configure');
    await click(tab);
    await click('close');
    await click('configure', 1);
    await click(tab);
    expect(api[tab]).toHaveBeenLastCalledWith(expect.objectContaining({ sourceId: 'B' }));
    first.resolve(page('A'));
    await flush();
    const row = document.querySelector<HTMLElement>('.ant-tabs-tabpane-active tr.ant-table-row');
    expect(row?.dataset.rowKey).toBe('B');
  });

  it('clears the previous rows before another source loads and only previews the new run', async () => {
    const second = Promise.withResolvers<ReturnType<typeof page>>();
    api.runs.mockResolvedValueOnce(page('A')).mockReturnValueOnce(second.promise);
    api.items.mockResolvedValueOnce(page('B'));
    await mount();
    await click('configure');
    await click('runs');
    await click('close');
    await click('configure', 1);
    await click('runs');
    expect(document.querySelector('.ant-tabs-tabpane-active tr.ant-table-row')).toBeNull();
    second.resolve(page('B'));
    await flush();
    await click('changes');
    expect(api.items).toHaveBeenCalledWith(expect.objectContaining({ runId: 'B' }));
  });

  it('prevents duplicate account binding even after collapsing and reopening', async () => {
    const pending = Promise.withResolvers<unknown>();
    api.bind.mockReturnValueOnce(pending.promise);
    api.accounts.mockResolvedValue(page('A'));
    api.users.mockResolvedValue(page('bob'));
    await mount();
    await click('configure');
    await click('accounts');
    await click('bind');
    document
      .querySelector('.ant-modal .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    await flush();
    document.querySelector<HTMLElement>('.ant-select-item-option')!.click();
    await flush();
    const ok = () =>
      document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
    const input = () =>
      document.querySelector<HTMLInputElement>('.ant-modal .ant-select-selection-search-input')!;
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    ok().click();
    ok().click();
    await vi.advanceTimersByTimeAsync(3000);
    vi.useRealTimers();
    expect(api.bind).toHaveBeenCalledExactlyOnceWith('A', 'bob');
    expect(input().disabled).toBe(true);
    const collapse = document.querySelector<HTMLButtonElement>('.ant-modal-footer button')!;
    expect(collapse.textContent).toBe('common.collapse');
    collapse.click();
    await flush();
    await click('bind');
    expect(input().disabled).toBe(true);
    pending.resolve({});
    await flush();
    expect(input().disabled).toBe(false);
    expect(api.accounts).toHaveBeenCalledTimes(2);
    expect(api.bind).toHaveBeenCalledTimes(1);
  });

  it('only offers users from the latest search and clears candidates on reopen', async () => {
    const first = Promise.withResolvers<ReturnType<typeof page>>();
    api.accounts.mockResolvedValue(page('A'));
    api.users
      .mockResolvedValueOnce(page('initial'))
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(page('alice'));
    await mount();
    await click('configure');
    await click('accounts');
    await click('bind');
    const input = document.querySelector<HTMLInputElement>(
      '.ant-modal .ant-select-selection-search-input',
    )!;
    for (const value of ['al', 'alice']) {
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await flush();
    }
    expect(api.users).toHaveBeenLastCalledWith(expect.objectContaining({ username: 'alice' }));
    first.resolve(page('albert'));
    await flush();
    const candidates = () =>
      [...document.querySelectorAll('.ant-select-item-option')].map((option) => option.textContent);
    expect(candidates()).toEqual(['alice (alice)']);
    document.querySelector<HTMLButtonElement>('.ant-modal-close')!.click();
    await flush();
    const next = Promise.withResolvers<ReturnType<typeof page>>();
    api.users.mockReset().mockReturnValueOnce(next.promise);
    await click('bind');
    expect(api.users).toHaveBeenCalledWith(expect.objectContaining({ username: '' }));
    document
      .querySelector('.ant-modal .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
    await flush();
    expect(candidates()).not.toContain('alice (alice)');
    next.resolve(page('bob'));
    await flush();
    expect(candidates()).toEqual(['bob (bob)']);
    document.querySelector<HTMLElement>('.ant-select-item-option')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();
    expect(api.bind).toHaveBeenCalledExactlyOnceWith('A', 'bob');
  });
});
