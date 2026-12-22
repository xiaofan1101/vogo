import { message, Modal } from 'ant-design-vue';

import { $t } from '#/locales';

import { STEP_UP_NOT_ENABLED_REASON } from './response-error-code';

/** 只在操作人可以自行解决时提供绑定入口。 */
export function showStepUpNotice(reason: string | undefined, text: string) {
  if (reason !== STEP_UP_NOT_ENABLED_REASON) {
    message.error(text);
    return;
  }
  Modal.confirm({
    title: $t('core.mfa.title'),
    content: text,
    okText: $t('security.enableMfa'),
    async onOk() {
      // 不是为了懒加载：路由启动时已静态加载。静态导入会形成「路由 → 守卫 → 接口 → 请求封装 → 本文件」的循环，点击时再取可以避开。
      const { router } = await import('#/router');
      await router.push({ path: '/profile', query: { tab: 'security' } });
    },
  });
}
