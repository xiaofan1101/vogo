import { notification } from 'ant-design-vue';

import { $t } from '#/locales';

/**
 * 后台要用 HTTPS 打开（localhost、127.0.0.1 除外）：分片上传、会员积分调整要用浏览器的 SHA-256（crypto.subtle），
 * 生成请求编号要用 crypto.randomUUID，浏览器只在安全上下文里提供它们。nginx 对外用 HTTPS、转发给 Server 用 HTTP 不受影响，
 * 浏览器只看地址栏的地址。用 http:// 打开时常驻提示，不让用户点到一半才失败。
 */
export function warnInsecureContext(): void {
  if (globalThis.isSecureContext) return;
  notification.warning({
    description: $t('core.secureContext.description'),
    duration: 0,
    key: 'insecure-context',
    message: $t('core.secureContext.title'),
  });
}
