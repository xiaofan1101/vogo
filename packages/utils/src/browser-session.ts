function isLocalHTTP() {
  return (
    typeof location !== 'undefined' &&
    location.protocol === 'http:' &&
    /^(?:localhost|.+\.localhost|127(?:\.\d+){3}|\[::1\])$/i.test(
      location.hostname,
    )
  );
}

/**
 * 浏览器自动收发 HttpOnly 会话。本类只读取同站点的 CSRF 证明，不能据此确认身份。
 * 固定本页打开或登录时的证明，旧页不能在另一个账号的会话下提交写请求。
 */
export class BrowserSession {
  readonly eventKey: string;
  /** 用于提示前端恢复登录，必须再由服务端校验会话并获取用户资料。 */
  get hint() {
    return this.signedOut ? '' : this.proof;
  }
  /** 非本机明文页面在发出登录信息前就停止。服务端还会独立校验环境和代理。 */
  get transportAllowed() {
    return (
      (typeof location !== 'undefined' && location.protocol === 'https:') ||
      isLocalHTTP()
    );
  }
  private readonly cookieName: string;

  private generation = 0;
  private marker: null | string | undefined;
  private proof: string;
  private reloadOnExpiry?: () => void;

  private signedOut = false;

  constructor(scope: 'admin' | 'member') {
    this.eventKey = `vogo:${scope}:session`;
    this.cookieName = `${isLocalHTTP() ? 'vogo-dev' : '__Host-vogo'}-${scope}-csrf`;
    this.proof = this.readProof();
    this.marker = this.readMarker();
    this.signedOut = this.marker === 'signed-out';
  }

  /** 浏览器未设置新的 Cookie 时，不能把已有会话当作新账号的登录结果。 */
  acceptLogin() {
    const next = this.readProof();
    if (!next || next === this.proof) return false;
    this.generation++;
    this.proof = next;
    this.signedOut = false;
    this.notify(crypto.getRandomValues(new Uint32Array(4)).join('-'));
    return true;
  }

  /**
   * 记录发起请求的页面会话。Cookie 会先于 storage 事件改变，响应和流式回调都要重新核对。
   * 仅当前页自己的登录或退出成功响应允许更换或删除证明，其他标签页发出的通知始终使旧请求失效。
   */
  capture() {
    const generation = this.generation;
    return (transition?: 'login' | 'logout') => {
      if (generation !== this.generation || this.markerChanged()) return false;
      const current = this.readProof();
      if (current === this.proof) return true;
      if (current) return transition === 'login';
      if (transition === 'logout') return true;
      // 自然过期不产生 storage 事件，持续停留在当前页也要重新进入登录流程。
      const reload = this.reloadOnExpiry;
      this.reloadOnExpiry = undefined;
      reload?.();
      return false;
    };
  }

  // 证明过期时不再发送旧值，受保护的请求交给服务端按未登录处理。
  csrf() {
    return (this.readProof() && this.proof) || 'anonymous';
  }

  end() {
    this.generation++;
    this.signedOut = true;
    // 旧标签页的延迟失败不能覆盖另一个标签页刚建立的会话。
    const current = this.readProof();
    if (current && current !== this.proof) return;
    this.proof = current;
    this.notify('signed-out');
  }

  /** storage 事件只携带变化通知，不保存会话凭据或 CSRF 证明。 */
  sync(reload: () => void) {
    this.reloadOnExpiry = reload;
    const changed = (event: StorageEvent) => {
      if (event.storageArea === localStorage && event.key === this.eventKey)
        reload();
    };
    const check = () => {
      if (this.readProof() !== this.proof || this.markerChanged()) reload();
    };
    window.addEventListener('storage', changed);
    window.addEventListener('pageshow', check);
    window.addEventListener('focus', check);
    return () => {
      if (this.reloadOnExpiry === reload) this.reloadOnExpiry = undefined;
      window.removeEventListener('storage', changed);
      window.removeEventListener('pageshow', check);
      window.removeEventListener('focus', check);
    };
  }

  private markerChanged() {
    const marker = this.readMarker();
    return (
      marker !== undefined &&
      this.marker !== undefined &&
      marker !== this.marker
    );
  }

  private notify(value: string) {
    try {
      localStorage.setItem(this.eventKey, value);
      this.marker = value;
    } catch {
      // 跨标签页同步还会在页面恢复时比较 Cookie。
    }
  }

  private readMarker() {
    try {
      return localStorage.getItem(this.eventKey);
    } catch {
      // 存储不可用时仍能在当前页通过 Cookie 复核会话。
      return undefined;
    }
  }

  private readProof() {
    if (typeof document === 'undefined') return '';
    const prefix = `${this.cookieName}=`;
    try {
      return (
        document.cookie
          .split(/;\s*/)
          .find((entry) => entry.startsWith(prefix))
          ?.slice(prefix.length) ?? ''
      );
    } catch {
      return '';
    }
  }
}
