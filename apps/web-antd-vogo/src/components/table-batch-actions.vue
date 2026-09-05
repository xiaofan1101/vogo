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
</script>

<template>
  <div
    v-if="selectedCount > 0"
    class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-primary/20 bg-primary/5 px-3 py-2"
  >
    <span class="text-sm text-muted-foreground">
      {{ $t('operations.common.selectedCount', { count: selectedCount }) }}
    </span>
    <a-space wrap>
      <a-popconfirm
        v-if="(allowStatus || allowEnable) && canChangeStatus"
        :title="$t('operations.common.batchEnableConfirm', { count: selectedCount })"
        @confirm="emit('enable')"
      >
        <a-button
          :disabled="busy"
          :loading="loadingAction === 'enable'"
          size="small"
          type="primary"
        >
          {{ $t('operations.common.batchEnable') }}
        </a-button>
      </a-popconfirm>
      <a-popconfirm
        v-if="(allowStatus || allowDisable) && canChangeStatus"
        :title="$t('operations.common.batchDisableConfirm', { count: selectedCount })"
        @confirm="emit('disable')"
      >
        <a-button :disabled="busy" :loading="loadingAction === 'disable'" size="small">
          {{ $t('operations.common.batchDisable') }}
        </a-button>
      </a-popconfirm>
      <a-popconfirm
        v-if="allowDelete && canDelete"
        :title="$t('operations.common.batchDeleteConfirm', { count: selectedCount })"
        @confirm="emit('delete')"
      >
        <a-button danger :disabled="busy" :loading="loadingAction === 'delete'" size="small">
          {{ $t('operations.common.batchDelete') }}
        </a-button>
      </a-popconfirm>
      <a-button :disabled="busy" size="small" type="link" @click="emit('clear')">
        {{ $t('operations.common.clearSelection') }}
      </a-button>
    </a-space>
  </div>
</template>
