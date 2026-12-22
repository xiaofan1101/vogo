<script setup lang="ts">
import { message } from 'ant-design-vue';

import { $t } from '#/locales';
import { interfaceNow } from '#/utils/interface-time';

import { buildRecoveryCodesText, downloadTextFile } from './mfa-recovery';

interface Props {
  /** 账号（用户名@租户），写进下载文件 */
  account: string;
  /** 恢复码明文，只在开启或重新生成后显示这一次 */
  codes: string[];
}

const props = defineProps<Props>();
const emit = defineEmits<{ done: [] }>();

async function copyCodes() {
  try {
    await navigator.clipboard.writeText(props.codes.join('\n'));
    message.success($t('core.mfa.copied'));
  } catch {
    message.error($t('core.mfa.copyFailed'));
  }
}

function downloadCodes() {
  const createdAt = interfaceNow().format('YYYY-MM-DD HH:mm:ss');
  const content = buildRecoveryCodesText(props.codes, {
    account: $t('core.mfa.recoveryFileAccount', { account: props.account }),
    createdAt: $t('core.mfa.recoveryFileCreatedAt', { time: createdAt }),
    note: $t('core.mfa.recoveryFileNote'),
    title: $t('core.mfa.recoveryFileTitle'),
  });
  downloadTextFile(`recovery-codes-${interfaceNow().format('YYYYMMDDHHmmss')}.txt`, content);
}
</script>

<template>
  <div data-testid="mfa-recovery-codes">
    <a-alert
      type="warning"
      show-icon
      class="mb-4"
      :message="$t('core.mfa.recoveryTitle')"
      :description="$t('core.mfa.recoveryDesc')"
    />
    <ul class="mb-4 grid max-w-md grid-cols-2 gap-2 rounded border p-4 font-mono text-base">
      <li v-for="code in codes" :key="code" data-testid="recovery-code">{{ code }}</li>
    </ul>
    <a-space>
      <a-button data-testid="copy-recovery-codes" @click="copyCodes">
        {{ $t('core.mfa.copyCodes') }}
      </a-button>
      <a-button data-testid="download-recovery-codes" @click="downloadCodes">
        {{ $t('core.mfa.downloadCodes') }}
      </a-button>
      <a-button type="primary" data-testid="recovery-codes-done" @click="emit('done')">
        {{ $t('core.mfa.savedCodes') }}
      </a-button>
    </a-space>
  </div>
</template>
