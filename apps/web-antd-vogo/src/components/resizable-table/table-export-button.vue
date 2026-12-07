<script lang="ts" setup>
import { ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { Button, Tooltip } from 'ant-design-vue';

import { $t } from '#/locales';

defineOptions({ name: 'TableExportButton' });

const props = defineProps<{
  run: () => Promise<unknown>;
  size?: 'middle' | 'small';
}>();

const exporting = ref(false);

async function onClick() {
  exporting.value = true;
  try {
    await props.run();
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <Tooltip :title="$t('operations.common.exportHint')">
    <Button data-test="table-export" :loading="exporting" :size="size" @click="onClick">
      <template #icon><IconifyIcon icon="lucide:download" /></template>
      {{ $t('operations.common.export') }}
    </Button>
  </Tooltip>
</template>
