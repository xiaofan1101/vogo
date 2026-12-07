<script lang="ts" setup>
import type { EncryptionApi } from '#/api/system/encryption';

import { message } from 'ant-design-vue';

import { t } from '../options';

defineOptions({ name: 'EncryptionGeneratedKeyDialog' });

const props = defineProps<{ generated?: EncryptionApi.GeneratedKey }>();
// adopt：开发环境已写进本服务器的主密钥目录时，直接换成这把主密钥（核对密码后保存）。
const emit = defineEmits<{ adopt: []; close: [] }>();

async function copyKey() {
  if (!props.generated) return;
  try {
    await navigator.clipboard.writeText(props.generated.key);
    message.success(t('copied'));
  } catch {
    message.error(t('copyFailed'));
  }
}
</script>

<template>
  <a-modal
    destroy-on-close
    :mask-closable="false"
    :open="Boolean(generated)"
    :title="t('generatedTitle')"
    @cancel="emit('close')"
  >
    <template v-if="generated">
      <a-alert class="mb-4" :message="t('generatedOnce')" show-icon type="warning" />
      <a-form layout="vertical">
        <a-form-item :label="t('generatedKey')">
          <div class="flex gap-2">
            <a-input
              class="font-mono"
              data-test="encryption-generated-key"
              readonly
              :value="generated.key"
            />
            <a-button @click="copyKey">{{ t('copy') }}</a-button>
          </div>
        </a-form-item>
        <a-form-item :label="t('fingerprint')">
          <span class="font-mono" data-test="encryption-generated-fingerprint">
            {{ generated.fingerprint }}
          </span>
        </a-form-item>
      </a-form>
      <!-- 开发环境已写进本服务器的主密钥目录；生产环境由运维放到每台服务器。 -->
      <template v-if="generated.saved">
        <a-alert
          class="mb-3"
          :message="t('generatedSavedNotice', { dir: generated.dir, file: generated.fileName })"
          show-icon
          type="success"
        />
        <ol class="mb-0 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
          <li>{{ t('generatedSavedStepOtherServers') }}</li>
          <li>{{ t('generatedSavedStepSave') }}</li>
        </ol>
      </template>
      <ol v-else class="mb-0 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
        <li>{{ t('generatedStepSave', { dir: generated.dir, file: generated.fileName }) }}</li>
        <li>{{ t('generatedStepPermission') }}</li>
        <li>{{ t('generatedStepSelect') }}</li>
      </ol>
    </template>
    <template #footer>
      <template v-if="generated?.saved">
        <a-button data-test="encryption-generated-later" @click="emit('close')">
          {{ t('generatedLater') }}
        </a-button>
        <a-button data-test="encryption-generated-adopt" type="primary" @click="emit('adopt')">
          {{ t('generatedAdopt') }}
        </a-button>
      </template>
      <a-button v-else type="primary" @click="emit('close')">{{ t('generatedDone') }}</a-button>
    </template>
  </a-modal>
</template>
