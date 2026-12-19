<script setup lang="ts">
import type { useSiblingOrder } from '#/composables/use-sibling-order';

import { computed } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

const props = defineProps<{ id: string; order: ReturnType<typeof useSiblingOrder> }>();
const current = computed(() => props.order.group(props.id));
function move(delta: number) {
  const group = current.value;
  const target = group?.ids[group.index + delta];
  if (target) return props.order.move(props.id, target);
}
function drag(event: DragEvent) {
  if (!event.dataTransfer) return;
  event.dataTransfer.effectAllowed = 'move';
  event.dataTransfer.setData('text/plain', props.id);
  props.order.start(props.id);
}
function over(event: DragEvent) {
  if (props.order.accepts(props.id)) event.preventDefault();
}
</script>
<template>
  <span
    v-if="current"
    class="inline-flex shrink-0 items-center gap-1 align-middle"
    @click.stop
    @dragover.stop="over"
    @drop.prevent.stop="order.drop(id)"
  >
    <span
      :draggable="!order.busy()"
      :title="$t('operations.common.dragOrder')"
      class="cursor-grab"
      @dragstart.stop="drag"
      @dragend="order.stop"
    >
      <IconifyIcon icon="lucide:grip-vertical" aria-hidden="true" />
    </span>
    <button
      v-for="delta in [-1, 1]"
      :key="delta"
      type="button"
      class="rounded p-0.5 hover:text-primary disabled:opacity-30"
      :disabled="order.busy() || !current.ids[current.index + delta]"
      :aria-label="$t(delta < 0 ? 'operations.common.moveUp' : 'operations.common.moveDown')"
      :title="$t(delta < 0 ? 'operations.common.moveUp' : 'operations.common.moveDown')"
      @keydown.stop
      @click.stop="move(delta)"
    >
      <IconifyIcon :icon="delta < 0 ? 'lucide:arrow-up' : 'lucide:arrow-down'" aria-hidden="true" />
    </button>
  </span>
</template>
