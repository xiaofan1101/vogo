import type { DeveloperProfile } from '../../api';

import { createApp, h, nextTick } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, describe, expect, it } from 'vitest';

import { copy, developerCopy as d } from '../../copy';
import DeveloperGate from './DeveloperGate.vue';

const profile: DeveloperProfile = {
  agreementVersion: 'v1',
  contactName: '',
  currentAgreementVersion: 'v1',
  displayName: 'Partner',
  email: 'partner@example.com',
  emailVerified: true,
  exists: true,
  maxTokenDays: 3650,
  status: 1,
  website: '',
};

const cleanup: (() => void)[] = [];
afterEach(() => cleanup.splice(0).forEach((close) => close()));

interface GateProps {
  error?: string;
  profile?: DeveloperProfile;
  requireDeveloper?: boolean;
  signedIn: boolean;
}

async function render(props: GateProps) {
  const host = document.createElement('div');
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ component: {}, path: '/:any(.*)*' }],
  });
  const app = createApp({
    render: () =>
      h(
        DeveloperGate,
        { error: '', loading: false, ...props },
        { default: () => h('p', 'content') },
      ),
  });
  app.use(router);
  app.mount(host);
  cleanup.push(() => app.unmount());
  await nextTick();
  return host.textContent ?? '';
}

describe('developer center gate', () => {
  it('asks guests to sign in before anything else', async () => {
    expect(await render({ signedIn: false })).toContain(d.signInFirst);
  });

  it('asks members to become developers on pages that need it', async () => {
    const text = await render({
      profile: { ...profile, exists: false },
      requireDeveloper: true,
      signedIn: true,
    });
    expect(text).toContain(d.profileFirst);
    expect(text).not.toContain('content');
  });

  it('tells suspended developers why they cannot continue', async () => {
    const text = await render({
      profile: { ...profile, status: 2 },
      requireDeveloper: true,
      signedIn: true,
    });
    expect(text).toContain(d.suspended);
  });

  it('shows the page to active developers and the error when the center is closed', async () => {
    expect(await render({ profile, requireDeveloper: true, signedIn: true })).toContain('content');
    expect(await render({ error: copy.requestFailed, signedIn: true })).toContain(
      copy.requestFailed,
    );
  });
});
