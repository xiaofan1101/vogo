import { createApp, nextTick, ref } from 'vue';

import { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';

import CmsDocument from '../index.vue';

const api = vi.hoisted(() => ({
  denied: new Set<string>(),
  hidden: new Set<string>(),
  categories: vi.fn(),
  documents: vi.fn(),
  removeCategory: vi.fn(),
  previewExport: vi.fn(),
  createExport: vi.fn(),
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => !api.denied.has(code)),
  }),
}));
vi.mock('@vben/common-ui', () => ({ SafeMarkdownBody: { render: () => null } }));
vi.mock('#/api/core/table-export', () => ({ exportTableFileApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: async () => ({ items: {} }) }));
vi.mock('#/api/system/deleted-data', () => ({}));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: api.previewExport,
  createExportTaskApi: api.createExport,
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({
    resource: ref('cms:doc'),
    canView: (key: string) => !api.hidden.has(key),
    canEdit: (key: string) => !api.hidden.has(key),
  }),
}));
vi.mock('#/api/cms/document', () => ({
  getCmsDocumentCategoryListApi: api.categories,
  getCmsDocumentListApi: api.documents,
  deleteCmsDocumentCategoryApi: api.removeCategory,
  deleteCmsDocumentApi: vi.fn(),
  setCmsDocumentCategoryStatusApi: vi.fn(),
  setCmsDocumentStatusApi: vi.fn(),
}));

const parent = { id: '1', pid: '0', name: 'Guides', status: 1 };
const child = { id: '9007199254740993', pid: parent.id, name: 'Installation', status: 1 };
const outside = { id: '3', pid: '99', name: 'Reference', status: 2 };
const page = (title: string) => ({ items: [{ id: title, title, status: 0 }], total: 25 });

let unmount: () => void;
async function mount(categories = [child, parent, outside]) {
  api.categories.mockImplementation(({ page, pageSize }) => ({
    items: categories.slice((page - 1) * pageSize, page * pageSize),
    total: categories.length,
  }));
  api.documents.mockImplementation(({ categoryId }) => page(`Result-${categoryId ?? 'all'}`));
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(CmsDocument);
  registerAntdComponents(app);
  app.directive('access', {
    mounted(element, binding) {
      if (api.denied.has(binding.value)) element.remove();
    },
  });
  unmount = () => {
    if (host.isConnected) app.unmount();
    host.remove();
  };
  app.mount(host);
  await vi.waitFor(() => expect(host.textContent).toContain('Result-all'));
  return host;
}
function node(root: Element, title: string) {
  const match = [...root.querySelectorAll<HTMLElement>('.ant-tree-title')].find((el) =>
    el.textContent?.includes(title),
  );
  if (!match) throw new Error(`Missing tree node ${title}`);
  return match;
}
function button(root: ParentNode, label: string) {
  const match = [...root.querySelectorAll('button')].find((el) => el.textContent?.trim() === label);
  if (!match) throw new Error(`Missing button ${label}`);
  return match;
}
afterEach(() => {
  unmount();
  document.body.replaceChildren();
  api.hidden.clear();
  api.denied.clear();
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

describe('document category navigation', () => {
  it('filters one document table, keeps submitted filters and clears cross-page selection', async () => {
    const host = await mount();
    expect(host.querySelectorAll('.ant-table-wrapper')).toHaveLength(1);
    const keyword = host.querySelector<HTMLInputElement>('form input.ant-input')!;
    keyword.value = 'intro';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    button(host, 'common.search').click();
    await vi.waitFor(() =>
      expect(api.documents).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: 'intro' })),
    );
    host.querySelector<HTMLInputElement>('.ant-table-row .ant-checkbox-input')!.click();
    await nextTick();
    const actions = host.querySelector('.list-page-toolbar')!;
    expect(button(actions, 'operations.common.batchDelete').disabled).toBe(false);
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await vi.waitFor(() =>
      expect(api.documents).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 })),
    );
    keyword.value = 'draft';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    node(host, child.name).click();
    await vi.waitFor(() => expect(host.textContent).toContain(`Result-${child.id}`));
    expect(api.documents).toHaveBeenLastCalledWith(
      expect.objectContaining({ categoryId: child.id, page: 1, keyword: 'intro' }),
    );
    expect(keyword.value).toBe('draft');
    expect(button(actions, 'operations.common.batchDelete').disabled).toBe(true);
    expect(api.categories).toHaveBeenCalledTimes(1);
    button(host, 'common.reset').click();
    await vi.waitFor(() =>
      expect(api.documents).toHaveBeenLastCalledWith(
        expect.objectContaining({ categoryId: child.id, keyword: '' }),
      ),
    );
    node(host, 'operations.docs.allDocuments').click();
    await vi.waitFor(() => expect(host.textContent).toContain('Result-all'));
    expect(api.documents.mock.lastCall![0].categoryId).toBeUndefined();
  });

  it('builds the hierarchy across pages and keeps visible children of inaccessible parents', async () => {
    const more = Array.from({ length: 99 }, (_, i) => ({
      ...parent,
      id: String(i + 10),
      name: `Folder ${i}`,
    }));
    const host = await mount([child, ...more, parent, outside]);
    await vi.waitFor(() => expect(api.categories).toHaveBeenCalledTimes(2));
    expect(
      node(host, child.name)
        .closest('.ant-tree-treenode')!
        .querySelectorAll('.ant-tree-indent-unit'),
    ).toHaveLength(2);
    node(host, outside.name).click();
    await vi.waitFor(() => expect(host.textContent).toContain('Result-3'));
    expect(api.documents).toHaveBeenLastCalledWith(
      expect.objectContaining({ categoryId: outside.id }),
    );
  });

  it('stops requesting category pages after leaving the page', async () => {
    let finish!: () => void;
    api.categories.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({ items: [parent], total: 200 });
        }),
    );
    await mount();
    unmount();
    finish();
    await nextTick();
    await nextTick();
    expect(api.categories).toHaveBeenCalledTimes(1);
  });

  it('keeps checkbox operations separate, ignores late documents and defaults new documents to the selected category', async () => {
    const host = await mount();
    node(host, parent.name)
      .closest('.ant-tree-treenode')!
      .querySelector<HTMLElement>('.ant-tree-checkbox')!
      .click();
    await nextTick();
    expect(host.querySelectorAll('.ant-tree-checkbox-checked')).toHaveLength(1);
    expect(api.documents).toHaveBeenCalledTimes(1);
    let finish!: (result: ReturnType<typeof page>) => void;
    api.documents.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    node(host, parent.name).click();
    await vi.waitFor(() =>
      expect(api.documents).toHaveBeenLastCalledWith(
        expect.objectContaining({ categoryId: parent.id }),
      ),
    );
    node(host, child.name).click();
    await vi.waitFor(() => expect(host.textContent).toContain(`Result-${child.id}`));
    finish(page('Stale'));
    await nextTick();
    await nextTick();
    expect(host.textContent).not.toContain('Stale');
    button(host, 'operations.docs.addDocument').click();
    await vi.waitFor(() =>
      expect(
        document.querySelector('.ant-drawer-body .ant-select-selection-item')?.textContent,
      ).toBe(child.name),
    );
  });

  it('returns to all documents when the active category is deleted', async () => {
    const host = await mount();
    node(host, child.name).click();
    await vi.waitFor(() => expect(host.textContent).toContain(`Result-${child.id}`));
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    api.categories.mockResolvedValue({ items: [parent], total: 1 });
    button(host, 'operations.common.delete').click();
    await vi.waitFor(() => expect(host.textContent).toContain('Result-all'));
    expect(api.removeCategory).toHaveBeenCalledExactlyOnceWith([child.id]);
    expect(api.documents.mock.lastCall![0].categoryId).toBeUndefined();
  });

  it('does not offer publication actions without permission', async () => {
    api.denied.add('cms:doc:publish');
    const host = await mount();
    expect(host.textContent).not.toContain('operations.docs.changeStatus');
    expect(host.textContent).not.toContain('operations.common.batchPublish');
  });

  it('does not query by a hidden document category field', async () => {
    api.hidden.add('categoryId');
    const host = await mount();
    node(host, parent.name).click();
    await nextTick();
    expect(host.textContent).toContain('Result-all');
    expect(api.documents).toHaveBeenCalledTimes(1);
  });

  it('adds a subcategory under the chosen parent without changing the document scope', async () => {
    const host = await mount();
    node(host, parent.name).querySelector('button')!.click();
    await vi.waitFor(() =>
      expect(
        document.querySelector('.ant-drawer-body .ant-select-selection-item')?.textContent,
      ).toBe(parent.name),
    );
    expect(api.documents).toHaveBeenCalledTimes(1);
  });

  it('keeps the selected category as the scope of export all', async () => {
    api.previewExport.mockResolvedValue({ total: 1, confirmRequired: false });
    const host = await mount();
    node(host, parent.name).click();
    await vi.waitFor(() => expect(host.textContent).toContain('Result-1'));
    host.querySelector<HTMLButtonElement>('[data-test="table-export"]')!.click();
    await vi.waitFor(() => expect(document.querySelector('.ant-dropdown-menu')).toBeTruthy());
    const action = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
      (el) => el.textContent?.includes('operations.common.exportAll'),
    )!;
    action.click();
    await vi.waitFor(() =>
      expect(api.createExport).toHaveBeenCalledWith('document', { categoryId: parent.id }, false),
    );
  });
});
