<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { SERVER_NODE_LIST_CODE, SERVER_NODES_PATH, t } from '../options';

defineOptions({ name: 'EncryptionGeneratedKeyDialog' });

defineProps<{ generated?: EncryptionApi.GeneratedKey }>();
// adopt：直接换成这把主密钥（核对密码后保存）。
const emit = defineEmits<{ adopt: []; close: [] }>();

// 默认 520px 放不下中文三个按钮，第三个会掉到下一行；600px 中英文一行放得下。
const MODAL_WIDTH = 600;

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
    :width="MODAL_WIDTH"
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
    <!-- 去同步是跳页，放左侧；稍后再换、换成这把主密钥是本弹窗的决定，放右侧。
         文案长的语言放不下一行时整组换到下一行，不把主按钮单独挤下去。
         按钮间距统一用 gap，去掉 antd 给相邻按钮加的左外边距。 -->
    <template #footer>
      <div class="flex flex-wrap items-center gap-2">
        <a-button
          v-if="hasAccessByCodes([SERVER_NODE_LIST_CODE])"
          class="!ms-0"
          data-test="encryption-generated-sync"
          @click="openServerNodes"
        >
          {{ t('openServerNodes') }}
        </a-button>
        <div class="ms-auto flex flex-wrap justify-end gap-2">
          <a-button class="!ms-0" data-test="encryption-generated-later" @click="emit('close')">
            {{ t('generatedLater') }}
          </a-button>
          <a-button
            class="!ms-0"
            data-test="encryption-generated-adopt"
            type="primary"
            @click="emit('adopt')"
          >
            {{ t('generatedAdopt') }}
          </a-button>
        </div>
      </div>
    </template>
  </a-modal>
</template>
