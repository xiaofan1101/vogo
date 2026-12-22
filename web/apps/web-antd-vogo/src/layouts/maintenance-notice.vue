<script lang="ts" setup>
import { computed } from 'vue';

import { $t } from '#/locales';

import { useMaintenanceNotice } from './maintenance-notice';

defineOptions({ name: 'MaintenanceNotice' });

const { scope, visible } = useMaintenanceNotice();
/** 悬停时的提示：平台整体维护和这个租户的维护说法不同，都说明只能查看、不能修改。 */
const hint = computed(() =>
  scope.value === 'platform'
    ? $t('tenant.maintenance.platformHint')
    : $t('tenant.maintenance.hint'),
);
</script>

<template>
  <!-- 固定在顶栏正中（顶栏默认高 50px），不占顶栏右侧按钮的位置；只有标签本身响应鼠标。 -->
  <div
    v-if="visible"
    class="pointer-events-none fixed top-0 left-1/2 z-[1001] flex h-[50px] -translate-x-1/2 items-center"
    data-test="maintenance-notice"
  >
    <a-tooltip :title="hint" placement="bottom">
      <a-tag
        class="pointer-events-auto m-0 cursor-default"
        color="warning"
        data-test="maintenance-tag"
      >
        {{ $t('tenant.maintenance.tag') }}
      </a-tag>
    </a-tooltip>
  </div>
</template>
