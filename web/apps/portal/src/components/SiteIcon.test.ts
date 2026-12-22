import { createApp, h, nextTick } from 'vue';

import { describe, expect, it } from 'vitest';

import SiteIcon from './SiteIcon';

async function renderIcon(name: string) {
  const host = document.createElement('div');
  const app = createApp({ render: () => h(SiteIcon, { name }) });
  app.mount(host);
  await nextTick();
  const html = host.innerHTML;
  app.unmount();
  return html;
}

describe('siteIcon', () => {
  it('renders a known icon', async () => {
    expect(await renderIcon('layers')).toContain('<svg');
  });

  it.each(['constructor', '__proto__', 'toString', 'rocket'])(
    'renders nothing for the unknown name %s',
    async (name) => {
      expect(await renderIcon(name)).not.toContain('<svg');
    },
  );
});
