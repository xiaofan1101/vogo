import { onActivated, onBeforeUnmount, onDeactivated, onMounted } from 'vue';

/**
 * 流程在任何地方办理成功后（本页打开的详情、顶部铃铛、我的通知）重新加载当前列表。
 * 页面被缓存、没有显示时不听，回来时再取一次。
 */
export function useFlowChanged(load: () => Promise<unknown>) {
  let wasDeactivated = false;
  const reload = () => {
    // 失败由请求层提示。
    void load().catch(() => {});
  };
  // 重复登记同一个函数只算一次。
  const listen = () => window.addEventListener('vogo:flow-changed', reload);
  const stop = () => window.removeEventListener('vogo:flow-changed', reload);

  onMounted(listen);
  onActivated(() => {
    if (wasDeactivated) reload();
    wasDeactivated = false;
    listen();
  });
  onDeactivated(() => {
    wasDeactivated = true;
    stop();
  });
  onBeforeUnmount(stop);
}
