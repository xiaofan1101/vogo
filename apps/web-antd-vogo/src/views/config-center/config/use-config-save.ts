import { ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { $t } from '#/locales';
export function useConfigSave() {
  const saving = ref(false);
  async function withSave(
    action: () => Promise<unknown>,
    close: () => void,
    reload: () => Promise<void>,
  ) {
    saving.value = true;
    try {
      await action();
      message.success($t('config-center.common.saveSuccess'));
      close();
      await reload();
    } finally {
      saving.value = false;
    }
  }

  return { saving, withSave };
}
export function confirmDelete(
  content: string,
  action: () => Promise<unknown>,
  reload: () => Promise<void>,
) {
  Modal.confirm({
    content,
    title: $t('config-center.common.confirmDelete'),
    async onOk() {
      await action();
      message.success($t('config-center.common.deleteSuccess'));
      await reload();
    },
  });
}
