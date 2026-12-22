<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getEncryptionStatusApi } from '#/api/server-center/encryption';
import { setEncryptionConfigured } from '#/layouts/encryption-notice';

import CurrentKey from './components/current-key.vue';
import HistoryTable from './components/history-table.vue';
import LocalKeysTable from './components/local-keys-table.vue';
import ProbeTable from './components/probe-table.vue';
import RewrapPanel from './components/rewrap-panel.vue';
import SettingsForm from './components/settings-form.vue';
import { ENCRYPTION_MANAGE_CODE, REWRAP_POLL_MS, t } from './options';

/**
 * 「Server中心 → 加密主密钥」页的内容。刷新和保存按钮在页面标题栏（index.vue），
 * 通过 defineExpose 暴露的 reload、save 调用。
 */
defineOptions({ name: 'EncryptionPanel' });

// 设置表单有没有没保存的改动；表单重建（刷新、保存成功）后会重新报告。
const emit = defineEmits<{ dirtyChange: [dirty: boolean] }>();

const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes([ENCRYPTION_MANAGE_CODE]));

const loading = ref(false);
const status = ref<EncryptionApi.Status>();
const settingsForm = ref<InstanceType<typeof SettingsForm>>();
// 本地主密钥列表：没用外部 KMS，或还有本地的历史主密钥（解开旧密文要用）时才列出。
const showLocalKeys = computed(
  () =>
    status.value?.current?.mode !== 'kms' ||
    status.value.history.some((key) => key.mode === 'local'),
);
// 有管理权限且读到状态后才能保存。
const canSave = computed(() => canManage.value && status.value !== undefined);
// 表单只在第一次打开、手动刷新和保存成功后按最新配置重建；定时刷新状态、切回标签页时不覆盖正在编辑的内容。
const formKey = ref(0);
let requestVersion = 0;
let pollTimer: ReturnType<typeof setTimeout> | undefined;
let disposed = false;
// 标签页切走时页面由 KeepAlive 保留：不显示时为 false，不再定时刷新。
let visible = true;
let activatedOnce = false;

function stopPolling() {
  if (pollTimer !== undefined) clearTimeout(pollTimer);
  pollTimer = undefined;
}

async function fetchStatus(options: { resetForm: boolean; silent: boolean }) {
  stopPolling();
  const version = ++requestVersion;
  if (!options.silent) loading.value = true;
  try {
    const data = await getEncryptionStatusApi();
    if (disposed || version !== requestVersion) return;
    status.value = data;
    setEncryptionConfigured(data.configured);
    if (options.resetForm) formKey.value++;
    // 重新加密运行中时定时刷新进度，切到别的标签页或离开页面后停止。
    if (visible && data.rewrap?.state === 'running') {
      pollTimer = setTimeout(() => {
        fetchStatus({ resetForm: false, silent: true }).catch(() => {});
      }, REWRAP_POLL_MS);
    }
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

function reload() {
  return fetchStatus({ resetForm: true, silent: false });
}

function refreshStatus() {
  return fetchStatus({ resetForm: false, silent: false });
}

function save() {
  return settingsForm.value?.save();
}

defineExpose({ canSave, loading, reload, save });

onMounted(reload);
// 第一次激活紧跟挂载，状态已在读取；之后每次切回标签页重新读取状态（主密钥持有情况、重新加密进度），表单保持原样。
onActivated(() => {
  visible = true;
  if (activatedOnce) refreshStatus().catch(() => {});
  activatedOnce = true;
});
onDeactivated(() => {
  visible = false;
  stopPolling();
});
onBeforeUnmount(() => {
  disposed = true;
  stopPolling();
});
</script>

<template>
  <div data-test="encryption-panel">
    <a-spin :spinning="loading && !status">
      <div v-if="status">
        <a-alert
          v-if="!status.configured"
          class="mb-4"
          data-test="encryption-not-configured"
          show-icon
          type="error"
        >
          <template #message>{{ t('notConfiguredTitle') }}</template>
          <template #description>{{ t('notConfiguredDescription') }}</template>
        </a-alert>
        <a-alert
          v-if="status.signingKeyState === 'unreadable'"
          class="mb-4"
          data-test="encryption-signing-unreadable"
          show-icon
          type="error"
        >
          <template #message>{{ t('signingUnreadableTitle') }}</template>
          <template #description>{{ t('signingUnreadableDescription') }}</template>
        </a-alert>

        <section>
          <h3 class="mb-3 mt-0 text-base font-semibold">{{ t('currentTitle') }}</h3>
          <CurrentKey :status="status" />
        </section>

        <section class="mt-6">
          <h3 class="mb-3 mt-0 text-base font-semibold">{{ t('probe.title') }}</h3>
          <ProbeTable :rows="status.nodeProbes" />
        </section>

        <section class="mt-6">
          <h3 class="mb-3 mt-0 text-base font-semibold">{{ t('settingsTitle') }}</h3>
          <SettingsForm
            :key="formKey"
            ref="settingsForm"
            :can-manage="canManage"
            :status="status"
            @dirty-change="emit('dirtyChange', $event)"
            @local-keys-changed="refreshStatus"
            @saved="reload"
          />
        </section>

        <!-- 用外部 KMS、又没有本地历史主密钥时，Server 节点不需要本地主密钥文件，不列出。 -->
        <section v-if="showLocalKeys" class="mt-6">
          <h3 class="mb-1 mt-0 text-base font-semibold">{{ t('localKeys.title') }}</h3>
          <p class="mb-3 mt-0 text-sm text-muted-foreground">{{ t('localKeys.description') }}</p>
          <LocalKeysTable :status="status" />
        </section>

        <section class="mt-6">
          <h3 class="mb-1 mt-0 text-base font-semibold">{{ t('historyTitle') }}</h3>
          <p class="mb-3 mt-0 text-sm text-muted-foreground">{{ t('historyDescription') }}</p>
          <HistoryTable :can-manage="canManage" :status="status" @removed="refreshStatus" />
        </section>

        <RewrapPanel :can-manage="canManage" :status="status" @started="refreshStatus" />
      </div>
    </a-spin>
  </div>
</template>
