<script setup lang="ts">
import { computed, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'TableRowActions' });

const props = withDefaults(defineProps<{ items?: Action[]; primaryCount?: 2 | 3 }>(), {
  items: () => [],
  primaryCount: 2,
});

interface Action {
  key: string;
  access?: string;
  danger?: boolean;
  disabled?: boolean;
  label: string;
  loading?: boolean;
  run: () => unknown;
  testId?: string;
  title?: string;
  visible?: boolean;
}

const { hasAccessByCodes } = useAccess();
const pending = ref<string>();
const actions = computed(() =>
  props.items
    .filter(
      (item) =>
        item.visible !== false && (item.access === undefined || hasAccessByCodes([item.access])),
    )
    .toSorted((a, b) => Number(Boolean(a.danger)) - Number(Boolean(b.danger))),
);
const shown = computed(() =>
  actions.value.length <= 3 ? actions.value : actions.value.slice(0, props.primaryCount),
);
const more = computed(() => actions.value.slice(shown.value.length));

async function run(item: Action) {
  if (pending.value || item.disabled || item.loading) return;
  const result = item.run();
  if (!result || typeof (result as PromiseLike<unknown>).then !== 'function') return;
  pending.value = item.key;
  try {
    await result;
  } catch {
    // 请求层已提示失败，保留本行以便用户重试。
  } finally {
    pending.value = undefined;
  }
}
</script>

<template>
  <div class="table-row-actions">
    <slot>
      <a-button
        v-for="item in shown"
        :key="item.key"
        type="link"
        size="small"
        :loading="item.loading || pending === item.key"
        :disabled="item.disabled || !!pending || item.loading"
        :danger="item.danger"
        :data-test="item.testId"
        :title="item.title || item.label"
        @click="run(item)"
        >{{ item.label }}</a-button
      >
      <a-dropdown v-if="more.length" :trigger="['click']">
        <a-button
          type="link"
          size="small"
          aria-haspopup="menu"
          :disabled="!!pending"
          :loading="more.some((item) => item.key === pending || item.loading)"
        >
          {{ $t('common.more') }} <IconifyIcon icon="lucide:chevron-down" />
        </a-button>
        <template #overlay>
          <a-menu>
            <a-menu-item
              v-for="(item, index) in more"
              :key="item.key"
              :class="{ 'danger-start': item.danger && index > 0 && !more[index - 1]?.danger }"
              :danger="item.danger"
              :disabled="item.disabled || item.loading || !!pending"
              :data-test="item.testId"
              :title="item.title"
              @click="run(item)"
              >{{ item.label }}</a-menu-item
            >
          </a-menu>
        </template>
      </a-dropdown>
    </slot>
  </div>
</template>

<style scoped>
.table-row-actions {
  display: flex;
  flex-wrap: nowrap;
  gap: 4px;
  align-items: center;
  white-space: nowrap;
}

.table-row-actions :deep(.ant-btn-link) {
  min-width: 0;
  padding-inline: 4px;
}

.table-row-actions :deep(.ant-btn-link > span:not(.ant-btn-loading-icon)) {
  overflow: hidden;
  text-overflow: ellipsis;
}

.table-row-actions :deep([aria-haspopup='menu']) {
  flex-shrink: 0;
}

.danger-start {
  margin-top: 4px;
  border-top: 1px solid hsl(var(--border));
}
</style>
