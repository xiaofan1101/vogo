<script setup lang="ts">
import { computed } from 'vue';

import { useAccess } from '@vben/access';

import { $t } from '#/locales';

defineOptions({ name: 'TableBatchActions' });

const props = withDefaults(defineProps<Props>(), {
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
  allowDelete?: boolean;
  allowDisable?: boolean;
  allowEnable?: boolean;
  allowStatus?: boolean;
  deleteAccessCode?: string;
  deleteDisabled?: boolean;
  disableDisabled?: boolean;
  enableDisabled?: boolean;
  loadingAction?: '' | 'delete' | 'disable' | 'enable';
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
const busy = computed(() => Boolean(props.loadingAction));
const selectionDisabled = computed(() => busy.value || props.selectedCount === 0);
const hasActions = computed(
  () =>
    ((props.allowStatus || props.allowEnable || props.allowDisable) && canChangeStatus.value) ||
    (props.allowDelete && canDelete.value),
);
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
  <div v-if="hasActions || selectedCount > 0" class="flex flex-wrap items-center justify-end gap-2">
    <span class="text-sm text-muted-foreground">
      {{ $t('operations.common.selectedCount', { count: selectedCount }) }}
    </span>
    <div class="flex flex-wrap items-center gap-2">
      <a-popconfirm
        v-if="(allowStatus || allowEnable) && canChangeStatus"
        :title="$t('operations.common.batchEnableConfirm', { count: selectedCount })"
        :disabled="selectionDisabled || enableDisabled"
        @confirm="confirmAction('enable')"
      >
        <a-button
          :disabled="selectionDisabled || enableDisabled"
          :loading="loadingAction === 'enable'"
          type="primary"
        >
          {{ $t('operations.common.batchEnable') }}
        </a-button>
      </a-popconfirm>
      <a-popconfirm
        v-if="(allowStatus || allowDisable) && canChangeStatus"
        :title="$t('operations.common.batchDisableConfirm', { count: selectedCount })"
        :disabled="selectionDisabled || disableDisabled"
        @confirm="confirmAction('disable')"
      >
        <a-button
          :disabled="selectionDisabled || disableDisabled"
          :loading="loadingAction === 'disable'"
        >
          {{ $t('operations.common.batchDisable') }}
        </a-button>
      </a-popconfirm>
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
      <a-button :disabled="selectionDisabled" @click="emit('clear')">
        {{ $t('operations.common.clearSelection') }}
      </a-button>
    </div>
  </div>
</template>
