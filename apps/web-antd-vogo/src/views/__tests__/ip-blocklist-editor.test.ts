import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import IpAllowlistEditor from '../system/config/ip-allowlist-editor.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const cleanup: Array<() => void> = [];

interface EditorProps {
  clientIp: string;
  mode?: 'allow' | 'block';
  value?: string;
}

async function mountEditor(props: EditorProps) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(IpAllowlistEditor, props) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  return host;
}

function status(host: HTMLElement) {
  const alert = host.querySelector('[data-test="ip-allowlist-status"]')!;
  return { text: alert.textContent ?? '', type: alert.className };
}

afterEach(() => cleanup.splice(0).forEach((dispose) => dispose()));

describe('global IP blocklist editor', () => {
  // 黑名单里有自己当前的 IP 时直接标红提醒（保存会被拒绝），也不提供「添加我当前的 IP」。
  it('warns when the current IP is in the blocklist and never offers to add it', async () => {
    const host = await mountEditor({
      clientIp: '203.0.113.9',
      mode: 'block',
      value: '203.0.113.0/24 # 扫描器',
    });
    expect(status(host).text).toContain('system.texts.ipBlocklistCurrentIncluded');
    expect(status(host).type).toContain('ant-alert-error');
    expect(host.querySelector('[data-test="ip-allowlist-add-current"]')).toBeNull();
  });

  it('shows that the current IP is outside the blocklist', async () => {
    const host = await mountEditor({
      clientIp: '198.51.100.7',
      mode: 'block',
      value: '203.0.113.0/24',
    });
    expect(status(host).text).toContain('system.texts.ipBlocklistCurrentOutside');
    expect(status(host).type).toContain('ant-alert-success');
    expect(host.querySelector('[data-test="ip-allowlist-add-current"]')).toBeNull();
  });

  it('explains that an empty blocklist blocks nothing', async () => {
    const host = await mountEditor({ clientIp: '198.51.100.7', mode: 'block', value: '' });
    expect(status(host).text).toContain('system.texts.ipBlocklistEmpty');
  });

  // 白名单模式不变：当前 IP 不在名单里时提供一键添加。
  it('keeps the allowlist behaviour by default', async () => {
    const host = await mountEditor({ clientIp: '198.51.100.7', value: '203.0.113.0/24' });
    expect(status(host).text).toContain('system.texts.ipAllowlistCurrentMissing');
    expect(host.querySelector('[data-test="ip-allowlist-add-current"]')).not.toBeNull();
  });
});
