<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { SERVER_NODE_LIST_CODE, SERVER_NODES_PATH, t } from '../options';

defineOptions({ name: 'EncryptionGeneratedKeyDialog' });

defineProps<{ generated?: EncryptionApi.GeneratedKey }>();
// adopt：直接换成这把主密钥（核对密码后保存）。
const emit = defineEmits<{ adopt: []; close: [] }>();

const router = useRouter();
const { hasAccessByCodes } = useAccess();

function openServerNodes() {
  emit('close');
  router.push(SERVER_NODES_PATH);
}
</script>

<template>
  <a-modal
    centered
    destroy-on-close
    :mask-closable="false"
    :open="Boolean(generated)"
    :title="t('generatedTitle')"
    @cancel="emit('close')"
  >
    <template v-if="generated">
      <!-- 主密钥内容不显示：它只在 Server 节点的主密钥目录里，别的节点在 Server中心同步。 -->
      <a-alert
        class="mb-3"
        data-test="encryption-generated-saved"
        :message="t('generatedSavedNotice', { dir: generated.dir, file: generated.fileName })"
        show-icon
        type="success"
      />
      <a-form layout="vertical">
        <a-form-item :label="t('fingerprint')">
          <span class="font-mono" data-test="encryption-generated-fingerprint">
            {{ generated.fingerprint }}
          </span>
        </a-form-item>
      </a-form>
      <ol class="mb-0 list-decimal space-y-1 ps-5 text-sm text-muted-foreground">
        <li>{{ t('generatedStepSync') }}</li>
        <li>{{ t('generatedSavedStepSave') }}</li>
      </ol>
    </template>
    <template #footer>
      <a-button
        v-if="hasAccessByCodes([SERVER_NODE_LIST_CODE])"
        data-test="encryption-generated-sync"
        @click="openServerNodes"
      >
        {{ t('openServerNodes') }}
      </a-button>
      <a-button data-test="encryption-generated-later" @click="emit('close')">
        {{ t('generatedLater') }}
      </a-button>
      <a-button data-test="encryption-generated-adopt" type="primary" @click="emit('adopt')">
        {{ t('generatedAdopt') }}
      </a-button>
    </template>
  </a-modal>
</template>
