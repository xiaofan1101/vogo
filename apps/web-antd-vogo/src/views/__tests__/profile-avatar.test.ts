import { createApp, defineComponent, h, nextTick } from 'vue';

import { useUserStore } from '@vben/stores';

import Antd from 'ant-design-vue';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  info: vi.fn(),
  setAvatar: vi.fn(),
}));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api', () => ({ getUserInfoApi: state.info }));
vi.mock('#/api/system/user', () => ({ setCurrentUserAvatarApi: state.setAvatar }));
vi.mock('@vben/icons', () => ({ IconifyIcon: defineComponent({ render: () => h('i') }) }));
vi.mock('#/components/avatar-upload.vue', () => ({
  default: defineComponent({
    props: ['src'],
    emits: ['uploaded'],
    setup(props, { emit }) {
      return () =>
        h('button', {
          class: 'fake-avatar-upload',
          'data-src': props.src,
          onClick: () => emit('uploaded', { attachmentId: '42', expiresAt: 1, url: 'new.png' }),
        });
    },
  }),
}));

import ProfileSummary from '../_core/profile/profile-summary.vue';

const cleanup: (() => void)[] = [];
const profile = {
  createdAt: '2026-01-02T03:04:05+08:00',
  deptName: '总部',
  email: '',
  gender: 0,
  phone: '',
  postNames: [],
  realName: 'Admin',
  roleNames: ['超级管理员'],
  userId: '1',
  username: 'admin',
};

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(avatar: string) {
  const pinia = createPinia();
  setActivePinia(pinia);
  useUserStore().setUserInfo({
    avatar,
    realName: 'Admin',
    userId: '1',
    username: 'admin',
  } as never);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ProfileSummary, { profile }) });
  app.use(pinia);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

beforeEach(() => {
  state.setAvatar.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('profile avatar', () => {
  it('sets the uploaded image as my avatar and shows it in the header right away', async () => {
    state.info.mockResolvedValue({
      avatar: 'new.png',
      avatarExpiresAt: 2,
      realName: 'Admin',
      userId: '1',
    });
    mount('');
    document.querySelector<HTMLButtonElement>('.fake-avatar-upload')!.click();
    await flush();

    expect(state.setAvatar).toHaveBeenCalledWith('42');
    expect(useUserStore().userInfo?.avatar).toBe('new.png');
    expect(document.body.textContent).toContain('总部');
    expect(document.body.textContent).toContain('超级管理员');
  });

  it('removes my avatar', async () => {
    state.info.mockResolvedValue({ avatar: '', realName: 'Admin', userId: '1' });
    mount('old.png');
    document.querySelector<HTMLButtonElement>('[data-test="profile-avatar-remove"]')!.click();
    await flush();

    expect(state.setAvatar).toHaveBeenCalledWith('0');
    expect(useUserStore().userInfo?.avatar).toBe('');
  });
});
