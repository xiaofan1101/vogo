<script lang="ts" setup>
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { getTenantAdminsApi, resetTenantAdminPasswordApi } from '#/api/tenant/tenant';
import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';

interface Props {
  open: boolean;
  tenant?: TenantApi.Item;
}

defineOptions({ name: 'TenantResetAdminPassword' });

const props = defineProps<Props>();
const emit = defineEmits<{ 'update:open': [value: boolean] }>();

const loading = ref(false);
const submitting = ref(false);
const candidates = ref<TenantApi.AdminCandidate[]>([]);
const fallbackAll = ref(false);
const selectedUserId = ref<string>();
const clearIpAllowlist = ref(false);
const result = ref<TenantApi.AdminPasswordResetResult>();

const title = computed(() =>
  props.tenant
    ? `${$t('tenant.list.resetAdminPasswordTitle')} - ${props.tenant.name}`
    : $t('tenant.list.resetAdminPasswordTitle'),
);

function clearState() {
  candidates.value = [];
  fallbackAll.value = false;
  selectedUserId.value = undefined;
  clearIpAllowlist.value = false;
  // 临时密码只保留到弹窗关闭为止。
  result.value = undefined;
}

async function loadCandidates(tenantId: string) {
  loading.value = true;
  try {
    const data = await getTenantAdminsApi(tenantId);
    candidates.value = data.items;
    fallbackAll.value = data.fallbackAll;
    if (data.items.length === 1) selectedUserId.value = data.items[0]?.userId;
  } catch {
    candidates.value = [];
  } finally {
    loading.value = false;
  }
}

watch(
  () => [props.open, props.tenant?.id] as const,
  ([open, tenantId]) => {
    clearState();
    if (open && tenantId) void loadCandidates(tenantId);
  },
  { immediate: true },
);

function close() {
  clearState();
  emit('update:open', false);
}

async function handleReset() {
  if (!props.tenant || !selectedUserId.value || submitting.value) return;
  submitting.value = true;
  try {
    result.value = await resetTenantAdminPasswordApi(
      props.tenant.id,
      selectedUserId.value,
      clearIpAllowlist.value,
    );
    message.success($t('tenant.list.resetAdminPasswordDone', { username: result.value.username }));
  } catch {
    // 请求层已提示错误，保留选择便于重试。
  } finally {
    submitting.value = false;
  }
}

async function handleCopy() {
  if (!result.value) return;
  try {
    await navigator.clipboard.writeText(result.value.temporaryPassword);
    message.success($t('tenant.list.copiedPassword'));
  } catch {
    message.error($t('tenant.list.copyFailed'));
  }
}

function candidateLabel(item: TenantApi.AdminCandidate) {
  return item.realName ? withNote(item.realName, item.username) : item.username;
}
</script>

<template>
  <a-modal
    centered
    :mask-closable="false"
    :open="open"
    :title="title"
    destroy-on-close
    @cancel="close"
  >
    <template v-if="result">
      <a-alert
        class="mb-4"
        show-icon
        type="warning"
        :message="$t('tenant.list.temporaryPasswordOnce')"
      />
      <a-alert
        v-if="result.mfaCleared"
        class="mb-4"
        data-test="mfa-cleared"
        show-icon
        type="info"
        :message="$t('tenant.list.resetAdminPasswordMfaCleared')"
      />
      <a-alert
        v-if="result.ipAllowlistCleared"
        class="mb-4"
        data-test="ip-allowlist-cleared"
        show-icon
        type="info"
        :message="$t('tenant.list.resetAdminPasswordIpAllowlistCleared')"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.list.temporaryPassword')">
          <a-input-group compact>
            <a-input
              class="font-mono"
              data-test="temporary-password"
              readonly
              style="width: calc(100% - 110px)"
              :value="result.temporaryPassword"
            />
            <a-button data-test="copy-password" style="width: 110px" @click="handleCopy">
              {{ $t('tenant.list.copyPassword') }}
            </a-button>
          </a-input-group>
        </a-form-item>
      </a-form>
    </template>
    <template v-else>
      <a-alert
        class="mb-4"
        show-icon
        type="info"
        :message="$t('tenant.list.resetAdminPasswordHint')"
      />
      <a-alert
        v-if="fallbackAll && candidates.length"
        class="mb-4"
        data-test="fallback-hint"
        show-icon
        type="warning"
        :message="$t('tenant.list.resetAdminPasswordFallback')"
      />
      <a-spin :spinning="loading">
        <a-empty
          v-if="!loading && !candidates.length"
          :description="$t('tenant.list.resetAdminPasswordEmpty')"
        />
        <a-radio-group v-else v-model:value="selectedUserId" class="flex w-full flex-col gap-2">
          <a-radio
            v-for="item in candidates"
            :key="item.userId"
            :data-test="`candidate-${item.userId}`"
            :value="item.userId"
          >
            <span>{{ candidateLabel(item) }}</span>
            <a-tag v-if="item.isTenantAdmin" class="ms-2" color="blue">
              {{ $t('tenant.list.tenantAdmin') }}
            </a-tag>
            <a-tag v-if="item.status !== 1" class="ms-2" color="red">
              {{ $t('tenant.common.disabled') }}
            </a-tag>
          </a-radio>
        </a-radio-group>
      </a-spin>
      <a-checkbox v-model:checked="clearIpAllowlist" class="mt-4" data-test="clear-ip-allowlist">
        {{ $t('tenant.list.resetAdminPasswordClearIpAllowlist') }}
      </a-checkbox>
    </template>
    <template #footer>
      <a-button v-if="result" data-test="close-result" type="primary" @click="close">
        {{ $t('tenant.common.confirm') }}
      </a-button>
      <template v-else>
        <a-button @click="close">{{ $t('tenant.common.cancel') }}</a-button>
        <a-button
          danger
          data-test="confirm-reset"
          type="primary"
          :disabled="!selectedUserId"
          :loading="submitting"
          @click="handleReset"
        >
          {{ $t('tenant.list.resetAdminPasswordConfirm') }}
        </a-button>
      </template>
    </template>
  </a-modal>
</template>
