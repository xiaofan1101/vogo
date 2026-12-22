import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { BrowserSession } from './browser-session';

const prefix = location.protocol === 'https:' ? '__Host-vogo' : 'vogo-dev';
let cookies = '';

beforeEach(() => {
  cookies = '';
  localStorage.clear();
  vi.spyOn(document, 'cookie', 'get').mockImplementation(() => cookies);
});

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
});

describe('browser session', () => {
  it('refreshes an active page once when the cookie expires without a storage event', () => {
    cookies = `${prefix}-admin-csrf=first`;
    const session = new BrowserSession('admin');
    const refresh = vi.fn();
    const stop = session.sync(refresh);
    const pending = session.capture();
    cookies = '';
    expect(pending('logout')).toBe(true);
    expect(refresh).not.toHaveBeenCalled();
    expect(pending()).toBe(false);
    expect(session.capture()()).toBe(false);
    expect(refresh).toHaveBeenCalledOnce();
    stop();
  });

  it('discards pending work on each local login and logout even if a proof repeats', () => {
    cookies = `${prefix}-admin-csrf=first`;
    const session = new BrowserSession('admin');
    const pending = session.capture();
    cookies = `${prefix}-admin-csrf=second`;
    expect(session.acceptLogin()).toBe(true);
    cookies = `${prefix}-admin-csrf=first`;
    expect(session.acceptLogin()).toBe(true);
    expect(pending()).toBe(false);
    const next = session.capture();
    expect(next()).toBe(true);
    session.end();
    expect(next()).toBe(false);
  });

  it('detects changes by another tab before its notification, including a repeated cookie', () => {
    cookies = `${prefix}-admin-csrf=first`;
    const session = new BrowserSession('admin');
    const other = new BrowserSession('admin');
    const pending = session.capture();
    cookies = `${prefix}-admin-csrf=second`;
    expect(pending()).toBe(false);
    expect(other.acceptLogin()).toBe(true);
    cookies = `${prefix}-admin-csrf=first`;
    expect(other.acceptLogin()).toBe(true);
    expect(pending()).toBe(false);
    expect(session.capture()()).toBe(false);
    expect(new BrowserSession('admin').capture()()).toBe(true);
  });

  it('checks cookies independently when storage is unavailable and isolates the two scopes', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('Storage disabled', 'SecurityError');
    });
    cookies = `${prefix}-admin-csrf=first; ${prefix}-member-csrf=member`;
    const admin = new BrowserSession('admin').capture();
    const member = new BrowserSession('member').capture();
    cookies = `${prefix}-admin-csrf=second; ${prefix}-member-csrf=member`;
    expect(admin()).toBe(false);
    expect(member()).toBe(true);
  });

  it('does not crash the page when the browser denies cookie access', () => {
    vi.spyOn(document, 'cookie', 'get').mockImplementation(() => {
      throw new DOMException('Cookies disabled', 'SecurityError');
    });
    const session = new BrowserSession('member');
    expect(session.hint).toBe('');
    expect(session.acceptLogin()).toBe(false);
  });

  it('restores only the matching audience without saving proofs or credentials', () => {
    cookies = `${prefix}-member-csrf=member-proof; ${prefix}-admin-csrf=admin-proof`;
    const member = new BrowserSession('member');
    const admin = new BrowserSession('admin');
    expect(member.hint).toBe('member-proof');
    expect(admin.hint).toBe('admin-proof');
    expect(admin.acceptLogin()).toBe(false);
    cookies = `${prefix}-member-csrf=member-proof; ${prefix}-admin-csrf=next-proof`;
    expect(admin.acceptLogin()).toBe(true);
    expect(admin.csrf()).toBe('next-proof');
    expect(member.csrf()).toBe('member-proof');
    expect(localStorage.getItem(admin.eventKey)).toBeTruthy();
    expect(JSON.stringify(localStorage)).not.toContain('proof');
  });

  it('keeps the old proof until a stale tab reloads and stops it after expiry', () => {
    cookies = `${prefix}-admin-csrf=first`;
    const session = new BrowserSession('admin');
    const reload = vi.fn();
    const stop = session.sync(reload);
    cookies = `${prefix}-admin-csrf=second`;
    expect(session.csrf()).toBe('first');
    window.dispatchEvent(new Event('pageshow'));
    expect(reload).toHaveBeenCalledOnce();
    stop();
    cookies = '';
    expect(session.csrf()).toBe('anonymous');
    expect(session.acceptLogin()).toBe(false);
  });

  it('prevents restoring an unconfirmed logout while allowing a fresh sign-in', () => {
    cookies = `${prefix}-admin-csrf=session-one`;
    new BrowserSession('admin').end();
    const session = new BrowserSession('admin');
    expect(session.hint).toBe('');
    expect(session.csrf()).toBe('session-one');
    cookies = `${prefix}-admin-csrf=session-two`;
    expect(session.acceptLogin()).toBe(true);
    expect(new BrowserSession('admin').hint).toBe('session-two');
  });
});
