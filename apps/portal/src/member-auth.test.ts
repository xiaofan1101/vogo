import { beforeEach, describe, expect, it } from 'vitest';

import { clearPending, newProof, readPending, sceneFor, storePending } from './member-auth';

beforeEach(() => sessionStorage.clear());
describe('member authorization browser binding', () => {
  it('keeps independent unpredictable proofs and discards expired or malformed state', () => {
    const verifier = newProof();
    expect(verifier).toMatch(/^[\w-]{43}$/);
    expect(newProof()).not.toBe(verifier);
    const flow = {
      flowId: '100',
      purpose: 'login',
      action: 'bind',
      verifier,
      createdAt: Date.now(),
    };
    storePending(flow);
    expect(readPending()?.flowId).toBe('100');
    storePending({ ...flow, createdAt: Date.now() - 300_001 });
    expect(readPending()).toBeUndefined();
    storePending({ ...flow, verifier: 'forged' });
    expect(readPending()).toBeUndefined();
    storePending({ ...flow, createdAt: Date.now() + 60_000 });
    expect(readPending()).toBeUndefined();
    clearPending();
    expect(readPending()).toBeUndefined();
  });
  it('selects only officially supported scenes', () => {
    const p = (provider: string, scenes: string[]) => ({
      id: '1',
      provider,
      scenes,
      allowRegistration: false,
    });
    expect(sceneFor(p('qq', ['web', 'provider_qr']), 'Desktop')).toBe('provider_qr');
    expect(sceneFor(p('qq', ['web', 'provider_qr']), 'Mobile QQ/9.0')).toBeUndefined();
    expect(sceneFor(p('wechat_mp', ['in_app']), 'MicroMessenger')).toBe('in_app');
    expect(sceneFor(p('wechat_mp', ['in_app']), 'Desktop')).toBeUndefined();
    expect(sceneFor(p('wechat_open', ['provider_qr']), 'MicroMessenger')).toBeUndefined();
    expect(sceneFor(p('alipay', ['web', 'broker_qr', 'in_app']), 'AlipayClient')).toBe('in_app');
    expect(sceneFor(p('douyin', ['web', 'provider_qr', 'in_app']), 'aweme')).toBe('in_app');
  });
});
