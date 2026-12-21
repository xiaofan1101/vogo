import { useAccessStore } from '@vben/stores';

import { adminBrowser } from '#/utils/browser-session';

/** pinia 持久化插件给 store 增加的重新读取方法（插件在 @vben/stores 里按需加载，类型不在本应用的编译范围内）。 */
interface HydratableAccessStore {
  $hydrate: (options?: { runHooks?: boolean }) => void;
  browserSession: null | string;
}

/** 账号发生变化时重新获取服务端用户与授权。锁屏、解锁只更新界面。 */
export function syncAccessAcrossTabs(
  namespace: string,
  reload: () => void = () => window.location.reload(),
): () => void {
  const key = `${namespace}-core-access`;
  const accessStore = useAccessStore() as unknown as HydratableAccessStore;

  accessStore.browserSession = adminBrowser.hint || null;
  const stop = adminBrowser.sync(reload);

  function onStorage(event: StorageEvent) {
    if (event.storageArea !== localStorage) return;
    // key 为 null 表示另一个标签页清空了 localStorage。
    if (event.key === null || (event.key === key && event.newValue === null)) {
      reload();
      return;
    }
    if (event.key !== key) return;
    accessStore.$hydrate({ runHooks: false });
  }

  window.addEventListener('storage', onStorage);
  return () => {
    stop();
    window.removeEventListener('storage', onStorage);
  };
}
