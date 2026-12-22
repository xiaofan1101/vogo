<script setup lang="ts">
import { computed, ref, useSlots } from 'vue';

import { useAccess } from '@vben/access';

import { $t } from '#/locales';

defineOptions({ name: 'TableBatchActions' });

const props = withDefaults(defineProps<Props>(), {
  actions: () => [],
  confirmDetail: '',
  allowDelete: false,
  allowDisable: false,
  allowEnable: false,
  allowStatus: false,
  deleteAccessCode: '',
  deleteDisabled: false,
  disableDisabled: false,
  enableDisabled: false,
  loadingAction: '',
  statusAccessCode: '',
});

const emit = defineEmits<{
  clear: [];
  delete: [];
  disable: [];
  enable: [];
}>();

interface Props {
  actions?: {
    key: string;
    label: string;
    danger?: boolean;
    disabled?: boolean;
    title?: string;
    confirm?: string;
    run: () => unknown;
  }[];
  busy?: boolean;
  confirmDetail?: string;
  allowDelete?: boolean;
  allowDisable?: boolean;
  allowEnable?: boolean;
  allowStatus?: boolean;
  deleteAccessCode?: string;
  deleteDisabled?: boolean;
  disableDisabled?: boolean;
  enableDisabled?: boolean;
  loadingAction?: '' | 'custom' | 'delete' | 'disable' | 'enable';
  selectedCount: number;
  statusAccessCode?: string;
}

const { hasAccessByCodes } = useAccess();
const canChangeStatus = computed(
  () => !props.statusAccessCode || hasAccessByCodes([props.statusAccessCode]),
);
const canDelete = computed(
  () => !props.deleteAccessCode || hasAccessByCodes([props.deleteAccessCode]),
);
const slots = useSlots();
const confirmStyle = { maxWidth: 'min(90vw, 420px)', overflowWrap: 'anywhere' } as const;
const activeAction = ref<string>();
const busy = computed(
  () => props.busy || Boolean(props.loadingAction) || activeAction.value !== undefined,
);

const selectionDisabled = computed(() => busy.value || props.selectedCount === 0);
const hasStandardActions = computed(
  () =>
    ((props.allowStatus || props.allowEnable || props.allowDisable) && canChangeStatus.value) ||
    (props.allowDelete && canDelete.value),
);

function hasActions() {
  return hasStandardActions.value || props.actions.length > 0 || Boolean(slots.default);
}

async function runCustom(action: NonNullable<Props['actions']>[number]) {
  if (selectionDisabled.value || action.disabled) return;
  activeAction.value = action.key;
  try {
    await action.run();
  } catch {
    // 请求层统一提示接口错误。保留当前勾选，允许用户重试。
  } finally {
    activeAction.value = undefined;
  }
}

function confirmAction(action: 'delete' | 'disable' | 'enable') {
  if (selectionDisabled.value) return;
  if (action === 'delete') {
    if (props.allowDelete && canDelete.value && !props.deleteDisabled) emit('delete');
  } else if (action === 'enable') {
    if ((props.allowStatus || props.allowEnable) && canChangeStatus.value && !props.enableDisabled)
      emit('enable');
  } else if (
    (props.allowStatus || props.allowDisable) &&
    canChangeStatus.value &&
    !props.disableDisabled
  ) {
    emit('disable');
  }
}
</script>

<template>
  <div v-if="hasActions() || selectedCount > 0" class="flex flex-wrap items-center gap-2">
    <div class="flex items-center gap-2" :class="{ 'border-e pe-2': hasActions() }">
      <span class="text-sm text-muted-foreground" aria-live="polite">
        {{ $t('operations.common.selectedCount', { count: selectedCount }) }}
      </span>
      <a-button type="link" :disabled="selectionDisabled" @click="emit('clear')">
        {{ $t('operations.common.clearSelection') }}
      </a-button>
    </div>
    <div v-if="hasActions()" class="flex flex-wrap items-center gap-2">
      <a-popconfirm
        v-if="(allowStatus || allowEnable) && canChangeStatus"
        :overlay-style="confirmStyle"
        :disabled="selectionDisabled || enableDisabled"
        @confirm="confirmAction('enable')"
      >
        <template #title>
          {{ $t('operations.common.batchEnableConfirm', { count: selectedCount }) }}
          <div v-if="confirmDetail" class="mt-1 text-muted-foreground">{{ confirmDetail }}</div>
        </template>
        <a-button
          :disabled="selectionDisabled || enableDisabled"
          :loading="loadingAction === 'enable'"
        >
          {{ $t('operations.common.batchEnable') }}
        </a-button>
      </a-popconfirm>
      <a-popconfirm
        v-if="(allowStatus || allowDisable) && canChangeStatus"
        :overlay-style="confirmStyle"
        :disabled="selectionDisabled || disableDisabled"
        @confirm="confirmAction('disable')"
      >
        <template #title>
          {{ $t('operations.common.batchDisableConfirm', { count: selectedCount }) }}
          <div v-if="confirmDetail" class="mt-1 text-muted-foreground">{{ confirmDetail }}</div>
        </template>
        <a-button
          :disabled="selectionDisabled || disableDisabled"
          :loading="loadingAction === 'disable'"
        >
          {{ $t('operations.common.batchDisable') }}
        </a-button>
      </a-popconfirm>
      <a-popconfirm
        v-for="action in actions"
        :key="action.key"
        :overlay-style="confirmStyle"
        :ok-button-props="{ danger: action.danger }"
        :title="
          action.confirm ||
          [action.label, $t('operations.common.selectedCount', { count: selectedCount })].join(
            ' · ',
          )
        "
        :disabled="selectionDisabled || action.disabled"
        @confirm="runCustom(action)"
      >
        <a-button
          :title="action.title"
          :loading="activeAction === action.key"
          :danger="action.danger"
          :disabled="selectionDisabled || action.disabled"
          >{{ action.label }}</a-button
        >
      </a-popconfirm>
      <slot :disabled="selectionDisabled"></slot>
      <a-popconfirm
        v-if="allowDelete && canDelete"
        :title="$t('operations.common.batchDeleteConfirm', { count: selectedCount })"
        :disabled="selectionDisabled || deleteDisabled"
        @confirm="confirmAction('delete')"
      >
        <a-button
          danger
          :disabled="selectionDisabled || deleteDisabled"
          :loading="loadingAction === 'delete'"
        >
          {{ $t('operations.common.batchDelete') }}
        </a-button>
      </a-popconfirm>
    </div>
  </div>
</template>
