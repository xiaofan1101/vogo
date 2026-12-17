<script setup lang="ts">
import { computed } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'TableRowMore' });

const props = defineProps<{ items: Action[] }>();

interface Action {
  key: string;
  access?: string;
  danger?: boolean;
  disabled?: boolean;
  label: string;
  run: () => unknown;
  visible?: boolean;
}

const { hasAccessByCodes } = useAccess();
const actions = computed(() =>
  props.items.filter(
    (item) =>
      item.visible !== false && (item.access === undefined || hasAccessByCodes([item.access])),
  ),
);
</script>

<template>
  <a-button
    v-if="actions.length === 1 && actions[0]"
    type="link"
    size="small"
    :disabled="actions[0].disabled"
    :danger="actions[0].danger"
    @click="actions[0].run()"
  >
    {{ actions[0].label }}
  </a-button>
  <a-dropdown v-else-if="actions.length" :trigger="['click']">
    <a-button type="link" size="small" aria-haspopup="menu">
      {{ $t('common.more') }} <IconifyIcon icon="lucide:chevron-down" />
    </a-button>
    <template #overlay>
      <a-menu>
        <a-menu-item
          v-for="item in actions"
          :key="item.key"
          :danger="item.danger"
          :disabled="item.disabled"
          @click="item.run()"
        >
          {{ item.label }}
        </a-menu-item>
      </a-menu>
    </template>
  </a-dropdown>
</template>
