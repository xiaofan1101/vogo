import type { BotConfigForm, BotConfigView, BotPlatform } from '#/api/bot';

/** 没有群机器人地址的平台。 */
export function supportsWebhook(platform: BotPlatform) {
  return platform !== 'telegram';
}

/** 能按后台账号私信的平台。 */
export function supportsPrivate(platform: BotPlatform) {
  return platform !== 'telegram';
}

/** 企业微信的群机器人地址没有加签。 */
export function supportsSigning(platform: BotPlatform) {
  return supportsWebhook(platform) && platform !== 'wecom';
}

/** 用已保存的配置生成表单初值；密钥和地址不回显，留空表示沿用。 */
export function botFormFrom(platform: BotPlatform, view?: BotConfigView | null): BotConfigForm {
  const app = view?.platform === platform ? view.app : undefined;
  const webhook = view?.platform === platform ? view.webhook : undefined;
  return {
    platform,
    webhook: { enabled: webhook?.enabled ?? false, secret: '', webhookUrl: '' },
    app: {
      agentId: app?.agentId ?? '',
      appId: app?.appId ?? '',
      corpId: app?.corpId ?? '',
      enabled: app?.enabled ?? false,
      groups: (app?.groups ?? []).map((group) => ({ ...group })),
      identitySourceId: app?.identitySourceId ?? '0',
      privateMessage: app?.privateMessage ?? false,
      robotCode: app?.robotCode ?? '',
      secret: '',
    },
  };
}

/** 返回表单里第一个没填的必填项的文案键；都填了返回空。留空的密钥和地址有已保存的值时不算没填。 */
export function missingBotField(
  form: BotConfigForm,
  saved?: BotConfigView | null,
): string | undefined {
  const { app, platform, webhook } = form;
  if (!webhook.enabled && !app.enabled) return 'bot.enableOne';
  const current = saved?.platform === platform ? saved : undefined;
  if (webhook.enabled && !webhook.webhookUrl.trim() && !current?.webhook.hasUrl) {
    return 'bot.webhookUrlRequired';
  }
  if (!app.enabled) return undefined;
  const required: Record<BotPlatform, string[]> = {
    dingtalk: [app.appId, app.robotCode],
    feishu: [app.appId],
    lark: [app.appId],
    telegram: [],
    wecom: [app.corpId, app.agentId],
  };
  if (required[platform].some((value) => !value.trim())) return 'bot.appRequired';
  if (!app.secret.trim() && !current?.app.hasSecret) return 'bot.secretRequired';
  return undefined;
}
