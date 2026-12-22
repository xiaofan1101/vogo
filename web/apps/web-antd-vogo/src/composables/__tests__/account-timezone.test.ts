import { nextTick } from 'vue';

import { preferences, resetPreferences, updatePreferences } from '@vben/preferences';
import { useTimezoneStore } from '@vben/stores';
import { getCurrentTimezone } from '@vben/utils';

import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { overridesPreferences } from '#/preferences';

import { setupAccountTimezone } from '../account-timezone';

let stop: () => void;

async function settle() {
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

beforeEach(async () => {
  await resetPreferences();
  setActivePinia(createPinia());
  stop = setupAccountTimezone();
});

afterEach(() => stop());

describe('account timezone', () => {
  it('saves the timezone chosen in the dialog into the preferences that follow the account', async () => {
    const store = useTimezoneStore();
    await store.setTimezone('Asia/Tokyo');

    expect(preferences.app.timezone).toBe('Asia/Tokyo');
    expect(getCurrentTimezone()).toBe('Asia/Tokyo');
  });

  it("applies the account's timezone when the account preferences are loaded", async () => {
    const store = useTimezoneStore();
    updatePreferences({ app: { timezone: 'Europe/Paris' } });
    await settle();

    expect(store.timezone).toBe('Europe/Paris');
    expect(getCurrentTimezone()).toBe('Europe/Paris');
  });

  it('starts with the timezone kept in the preferences', async () => {
    updatePreferences({ app: { timezone: 'America/New_York' } });
    const store = useTimezoneStore();
    await settle();

    expect(store.timezone).toBe('America/New_York');
  });

  it('ignores a timezone the browser does not know', async () => {
    const store = useTimezoneStore();
    await store.setTimezone('Asia/Tokyo');
    updatePreferences({ app: { timezone: 'Mars/Olympus' } });
    await settle();

    expect(store.timezone).toBe('Asia/Tokyo');
    expect(getCurrentTimezone()).toBe('Asia/Tokyo');
  });

  it('offers every timezone the browser supports', async () => {
    const options = await useTimezoneStore().getTimezoneOptions();

    expect(options.length).toBeGreaterThan(300);
    expect(options.some((option) => option.value === 'Asia/Shanghai')).toBe(true);
  });

  it("defaults to this computer's timezone when the account has not chosen one", () => {
    expect(overridesPreferences.app?.timezone).toBe(
      Intl.DateTimeFormat().resolvedOptions().timeZone,
    );
  });
});
