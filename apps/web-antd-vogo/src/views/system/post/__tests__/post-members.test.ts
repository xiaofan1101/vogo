import type { DirectiveBinding, Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PostManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ codes: [] as string[], posts: vi.fn(), users: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/post', () => ({
  deletePostApi: vi.fn(),
  createPostApi: vi.fn(),
  updatePostApi: vi.fn(),
  getPostListApi: mocks.posts,
  setPostStatusApi: vi.fn(),
}));
vi.mock('#/api/system/user', () => ({ getUserListApi: mocks.users }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn().mockResolvedValue({ items: {} }),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
// 页面监听 change 事件；不声明时会落到根元素上，被表格勾选框冒泡的原生 change 触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 与 v-access:code 的真实行为一致：没有权限码时移除元素。
function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !mocks.codes.includes(binding.value)) element.remove();
}

async function mountPosts() {
  mocks.posts.mockResolvedValue({
    items: [{ code: 'dev', id: '11', name: '开发', remark: '', sort: 1, status: 1 }],
    total: 1,
  });
  mocks.users.mockResolvedValue({
    items: [{ deptName: '研发部', id: '42', realName: '张三', status: 1, username: 'zhangsan' }],
    total: 1,
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(PostManagement) });
  app.use(Antd);
  app.directive('access', { mounted: removeWithoutCode });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function membersButton() {
  return [...document.querySelectorAll<HTMLButtonElement>('main .ant-table-tbody button')].find(
    (button) => button.textContent?.trim() === 'system.texts.members',
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  mocks.codes = [];
});

describe('post members', () => {
  it('lists the accounts holding a post from the post list', async () => {
    mocks.codes = ['system:user:list'];
    await mountPosts();
    membersButton()!.click();
    await flush();

    expect(mocks.users).toHaveBeenCalledWith(
      expect.objectContaining({ filters: JSON.stringify({ postId: '11' }), page: 1 }),
    );
    const drawer = document.querySelector<HTMLElement>('.ant-drawer-content')!;
    expect(drawer.querySelector('.ant-drawer-title')?.textContent).toBe(
      'system.texts.postMembersArg0 开发',
    );
    expect(drawer.querySelector('.ant-table-tbody')?.textContent).toContain('zhangsan');
  });

  it('offers the post members only to operators who may list accounts', async () => {
    await mountPosts();
    expect(document.querySelector('main .ant-table-tbody')?.textContent).toContain('开发');
    expect(membersButton()).toBeUndefined();
  });
});
