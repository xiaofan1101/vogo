import { afterEach, describe, expect, it, vi } from 'vitest';

import { onMemberUnauthorized, request } from './api';
import { copy } from './copy';

afterEach(() => {
  localStorage.clear();
  vi.unstubAllGlobals();
});

function stubFetch(status: number) {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () => new Response(JSON.stringify({ code: 61, message: '登录已失效' }), { status }),
    ),
  );
}

describe('portal request', () => {
  it('ends the member session when a request with a member token is rejected as unauthorized', async () => {
    const handler = vi.fn();
    onMemberUnauthorized(handler);
    localStorage.setItem('portalToken', 'expired');
    stubFetch(401);

    await expect(request('/member/profile')).rejects.toThrow('登录已失效');

    expect(handler).toHaveBeenCalledTimes(1);
  });

  it('reports a readable failure when the gateway answers with a non-JSON page', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('<html>502 Bad Gateway</html>', { status: 502 })),
    );

    await expect(request('/site/config')).rejects.toThrow(copy.requestFailed);
  });

  it('leaves anonymous requests alone when they are rejected as unauthorized', async () => {
    const handler = vi.fn();
    onMemberUnauthorized(handler);
    stubFetch(401);

    await expect(request('/member/profile')).rejects.toThrow();

    expect(handler).not.toHaveBeenCalled();
  });
});
