<script setup lang="ts">
import { onDeactivated } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

defineOptions({ name: 'APITokenSecret' });
/** 签发或轮换后展示一次 Token 明文；关闭或离开页面后清掉，不能再看。 */
const secret = defineModel<string>('secret', { default: '' });
const t = (key: string) => $t(`api-management.${key}`);

async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value);
    message.success(t('copied'));
  } catch {
    message.warning(t('copyManually'));
  }
}
onDeactivated(() => {
  secret.value = '';
});
</script>
<template>
  <a-modal
    :open="!!secret"
    :title="t('tokenCreated')"
    :footer="null"
    destroy-on-close
    @cancel="secret = ''"
  >
    <a-alert type="warning" show-icon :message="t('showOnce')" />
    <a-textarea :value="secret" readonly :rows="4" class="api-secret" dir="ltr" />
    <div class="api-secret-footer">
      <a-button @click="copy">{{ t('copy') }}</a-button>
      <a-button type="primary" @click="secret = ''">{{ t('stored') }}</a-button>
    </div>
  </a-modal>
</template>
<style scoped>
.api-secret {
  margin: 18px 0;
  font-family: monospace;
}

.api-secret-footer {
  display: flex;
  gap: 8px;
  align-items: center;
  justify-content: flex-end;
}
</style>
