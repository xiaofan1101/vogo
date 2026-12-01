import { useAccessStore } from '@vben/stores';

/** pinia 持久化插件给 store 增加的重新读取方法（插件在 @vben/stores 里按需加载，类型不在本应用的编译范围内）。 */
interface HydratableAccessStore {
  $hydrate: (options?: { runHooks?: boolean }) => void;
  accessToken: null | string;
}

/**
 * 跨标签页同步后台登录状态。登录状态保存在 localStorage，另一个标签页退出、换账号登录、锁屏或解锁时，
 * 浏览器只在其他标签页触发 storage 事件：
 * - 访问令牌变了或被清掉（退出、换账号）：整页重新加载，由路由守卫按新的登录状态进入登录页或重建菜单；
 * - 只有锁屏等其他状态变化：直接跟随，不打断当前页面。
 */
export function syncAccessAcrossTabs(
  namespace: string,
  reload: () => void = () => window.location.reload(),
): () => void {
  const key = `${namespace}-core-access`;
  const accessStore = useAccessStore() as unknown as HydratableAccessStore;

  function onStorage(event: StorageEvent) {
    if (event.storageArea !== localStorage) return;
    // key 为 null 表示另一个标签页清空了 localStorage。
    if (event.key === null || (event.key === key && event.newValue === null)) {
      reload();
      return;
    }
    if (event.key !== key) return;
    const previousToken = accessStore.accessToken;
    accessStore.$hydrate({ runHooks: false });
    if (accessStore.accessToken !== previousToken) reload();
  }

  window.addEventListener('storage', onStorage);
  return () => window.removeEventListener('storage', onStorage);
}
