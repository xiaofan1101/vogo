import { describe, expect, it } from 'vitest';

import { createUploadQueue } from '../system/attachment/upload-queue';

function httpError(status: number, headers: Record<string, string> = {}) {
  return Object.assign(new Error(`HTTP ${status}`), { response: { headers, status } });
}

function rateLimited(retryAfter: string) {
  return httpError(429, { 'retry-after': retryAfter });
}

describe('attachment upload queue', () => {
  it('uploads at most four files at the same time', async () => {
    let active = 0;
    let peak = 0;
    const queue = createUploadQueue<number>({
      upload: async () => {
        active++;
        peak = Math.max(peak, active);
        await new Promise((resolve) => setTimeout(resolve, 0));
        active--;
      },
    });

    await Promise.all(Array.from({ length: 20 }, (_, index) => queue.add(index)));

    expect(peak).toBe(4);
  });

  it('pauses the whole queue for Retry-After on 429 and retries the same file', async () => {
    const waits: number[] = [];
    const calls: number[] = [];
    let limited = true;
    const queue = createUploadQueue<number>({
      concurrency: 1,
      upload: async (item) => {
        calls.push(item);
        if (item === 1 && limited) {
          limited = false;
          throw rateLimited('7');
        }
      },
      wait: async (ms) => {
        waits.push(ms);
      },
    });

    await Promise.all([queue.add(0), queue.add(1), queue.add(2)]);

    expect(waits).toEqual([7000]);
    expect(calls).toEqual([0, 1, 1, 2]);
  });

  it('fails a file on other errors without stopping the rest', async () => {
    const queue = createUploadQueue<number>({
      upload: async (item) => {
        if (item === 0) throw httpError(400);
      },
      wait: async () => {},
    });

    const results = await Promise.allSettled([queue.add(0), queue.add(1)]);

    expect(results.map((result) => result.status)).toEqual(['rejected', 'fulfilled']);
  });

  it('gives up after the retry limit and waits the default time without Retry-After', async () => {
    const waits: number[] = [];
    const queue = createUploadQueue<number>({
      maxRetries: 2,
      upload: async () => {
        throw rateLimited('');
      },
      wait: async (ms) => {
        waits.push(ms);
      },
    });

    await expect(queue.add(0)).rejects.toMatchObject({ response: { status: 429 } });
    expect(waits).toEqual([5000, 5000]);
  });
});
