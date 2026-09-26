import { webcrypto } from 'node:crypto';

import { beforeEach, describe, expect, it } from 'vitest';

import { createPointsRequests } from './points-request';

const cryptoApi = webcrypto as unknown as Crypto;
const intent = { memberId: '123', points: 10, reason: '活动奖励' };
beforeEach(() => sessionStorage.clear());
describe('points request identity', () => {
  it('reuses an uncertain request after retry and component reload', async () => {
    const first = await createPointsRequests(sessionStorage, cryptoApi).prepare(
      'tenant:user',
      intent,
    );
    const retry = await createPointsRequests(sessionStorage, cryptoApi).prepare('tenant:user', {
      ...intent,
    });
    expect(retry).toBe(first);
    expect(sessionStorage.key(0)).not.toContain(intent.reason);
  });
  it('creates the next business request only after success is confirmed', async () => {
    const requests = createPointsRequests(sessionStorage, cryptoApi);
    const first = await requests.prepare('tenant:user', intent);
    await requests.complete('tenant:user', intent);
    expect(await requests.prepare('tenant:user', intent)).not.toBe(first);
  });
  it('isolates actors and different adjustments', async () => {
    const requests = createPointsRequests(sessionStorage, cryptoApi);
    const first = await requests.prepare('tenant:user', intent);
    expect(await requests.prepare('other:user', intent)).not.toBe(first);
    expect(await requests.prepare('tenant:user', { ...intent, points: 11 })).not.toBe(first);
  });
  it('does not issue a request key when durable browser storage fails', async () => {
    const storage = {
      getItem: () => null,
      setItem: () => {
        throw new Error('quota');
      },
    } as unknown as Storage;
    await expect(
      createPointsRequests(storage, cryptoApi).prepare('tenant:user', intent),
    ).rejects.toThrow('quota');
  });
});
