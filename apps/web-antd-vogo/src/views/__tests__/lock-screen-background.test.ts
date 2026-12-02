import { describe, expect, it, vi } from 'vitest';

vi.mock('#/api/core/lock-screen', () => ({ getLockScreenBackgroundApi: vi.fn() }));

const { nextRefreshDelay, toLockScreenBackground } =
  await import('../../layouts/lock-screen-background');

const image = (id: string, expiresAt: number) => ({
  expiresAt,
  id,
  name: id,
  source: 'tenant' as const,
  url: `https://img.test/${id}.jpg`,
});

describe('lock screen background refresh', () => {
  it('refreshes one minute before the earliest image link expires', () => {
    const now = 1_000_000_000_000;
    const delay = nextRefreshDelay(
      [image('1', now / 1000 + 300), image('2', now / 1000 + 600)],
      now,
    );

    expect(delay).toBe(240_000);
  });

  it('waits at least 30 seconds between refreshes and skips refreshing without images', () => {
    const now = 1_000_000_000_000;

    expect(nextRefreshDelay([image('1', now / 1000 + 10)], now)).toBe(30_000);
    expect(nextRefreshDelay([], now)).toBeNull();
  });

  it('passes only what the lock screen needs', () => {
    const background = toLockScreenBackground({
      color: '',
      imageId: '0',
      images: [image('7', 1)],
      intervalSeconds: 60,
      mode: 'gallery',
      playMode: 'random',
      source: 'tenant',
    });

    expect(background).toEqual({
      color: '',
      images: [{ id: '7', url: 'https://img.test/7.jpg' }],
      intervalSeconds: 60,
      mode: 'gallery',
      playMode: 'random',
    });
  });
});
