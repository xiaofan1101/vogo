import { preferences } from '@vben/preferences';

import { apiBaseURL } from '#/api/request';
import { adminBrowser } from '#/utils/browser-session';

/** 收件箱和执行日志共用。请求发出、流建立、事件分块和回调之间都可能切换账号。 */
export async function readSessionEvents(
  path: string,
  signal: AbortSignal,
  refused: (status: number) => Error,
  onEvent: (event: string) => void,
) {
  const current = adminBrowser.capture();
  function checkSession() {
    if (signal.aborted || !current()) throw new DOMException('', 'AbortError');
  }

  checkSession();
  const response = await fetch(`${apiBaseURL}${path}`, {
    credentials: 'same-origin',
    headers: {
      Accept: 'text/event-stream',
      'Accept-Language': preferences.app.locale,
    },
    signal,
  });
  const reader = response.body?.getReader();
  try {
    checkSession();
    if (!response.ok || !reader) throw refused(response.status);
    const decoder = new TextDecoder();
    let buffer = '';
    for (;;) {
      const { done, value } = await reader.read();
      checkSession();
      if (done) return;
      buffer += decoder.decode(value, { stream: true });
      const events = buffer.split('\n\n');
      buffer = events.pop() || '';
      for (const event of events) {
        checkSession();
        onEvent(event);
      }
    }
  } catch (error) {
    try {
      await reader?.cancel();
    } catch {
      // 已中断或关闭的连接可能无法再次取消。
    }
    checkSession();
    throw error;
  }
}
