import { afterEach, describe, expect, it, vi } from 'vitest';

const notice = vi.hoisted(() => ({ warning: vi.fn() }));
vi.mock('ant-design-vue', () => ({ notification: notice }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const { warnInsecureContext } = await import('../secure-context');

afterEach(() => {
  vi.unstubAllGlobals();
  notice.warning.mockReset();
});

describe('warnInsecureContext', () => {
  it('keeps a warning open when the admin is opened over plain HTTP', () => {
    vi.stubGlobal('isSecureContext', false);
    warnInsecureContext();
    expect(notice.warning).toHaveBeenCalledWith(
      expect.objectContaining({ duration: 0, message: 'core.secureContext.title' }),
    );
  });

  it('stays quiet over HTTPS', () => {
    vi.stubGlobal('isSecureContext', true);
    warnInsecureContext();
    expect(notice.warning).not.toHaveBeenCalled();
  });
});
