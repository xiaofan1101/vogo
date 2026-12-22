import type { NoticeApi } from '#/api/notification-center/notice';

import { h } from 'vue';

import { Modal } from 'ant-design-vue';

import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

type ChannelPreview = NoticeApi.SendPreview['channels'][number];

/** 发到群、Webhook 或私信的渠道写明发到哪些地方，邮件和短信写条数。 */
function channelLine({ channel, sendCount, targets }: ChannelPreview): string {
  const name = $t(`notification-center.${channel}`);
  if (channel === 'email' || channel === 'sms') {
    return $t('notification-center.sendCount', { channel: name, count: sendCount });
  }
  const privateCount = sendCount - targets.length;
  const places = [
    ...targets,
    ...(privateCount > 0 ? [$t('notification-center.sendPrivate', { count: privateCount })] : []),
  ];
  return places.length > 0
    ? $t('notification-center.willSendTo', { channel: name, targets: joinList(places) })
    : $t('notification-center.sendCount', { channel: name, count: 0 });
}

function channelNotes({ channel, sendCount, skippedCount, unreachableCount }: ChannelPreview) {
  return [
    unreachableCount > 0 &&
      $t(`notification-center.${channel === 'sms' ? 'withoutPhone' : 'withoutEmail'}`, {
        count: unreachableCount,
      }),
    skippedCount > 0 && $t('notification-center.sendSkipped', { count: skippedCount }),
    channel === 'sms' && sendCount > 0 && $t('notification-center.smsSplitHint'),
  ].filter((text): text is string => !!text);
}

/** 预览里会发出的外部投递总数。 */
export function previewSendCount(preview: NoticeApi.SendPreview): number {
  return preview.channels.reduce((total, item) => total + item.sendCount, 0);
}

/**
 * 发布、补发前的确认框：写明接收人数、每个外部渠道发多少条、发到哪些群、多少人没有可用地址。
 * 点确定才执行 run，执行期间确认框保持打开；返回是否已执行成功。
 */
export function confirmNoticeSend(
  kind: 'publish' | 'resend',
  subject: string,
  preview: NoticeApi.SendPreview,
  run: () => Promise<unknown>,
): Promise<boolean> {
  const line = (text: string, note = false) =>
    h('p', { class: note ? 'mb-1 text-xs text-muted-foreground' : 'mb-1' }, text);
  // 补发只补外部渠道，站内消息不会重发，人数写成当前接收人。
  const recipients = kind === 'publish' ? 'sendRecipients' : 'resendRecipients';
  return new Promise((resolve) => {
    Modal.confirm({
      content: () =>
        h('div', { 'data-test': 'notice-send-preview' }, [
          line(subject),
          line($t(`notification-center.${recipients}`, { count: preview.recipientCount })),
          ...preview.channels.flatMap((item) => [
            line(channelLine(item)),
            ...channelNotes(item).map((text) => line(text, true)),
          ]),
        ]),
      okText: $t(`notification-center.${kind}`),
      onCancel: () => resolve(false),
      async onOk() {
        await run();
        resolve(true);
      },
      title: $t(`notification-center.${kind}Title`),
      width: 520,
    });
  });
}
