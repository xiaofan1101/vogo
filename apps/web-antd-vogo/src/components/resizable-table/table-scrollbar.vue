<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { useEventListener, useResizeObserver } from '@vueuse/core';

import { $t } from '#/locales';

defineOptions({ name: 'TableScrollbar' });

const props = defineProps<{ body: HTMLElement }>();
const body = computed(() => props.body);
const table = computed(() => props.body.querySelector('table'));
const width = ref(0);
const limit = ref(0);
const position = ref(0);
const rtl = ref(false);

function syncPosition() {
  // RTL 的起点在右端，scrollLeft 向左滚动时为负值。触控板回弹可能短暂超出范围。
  position.value = Math.min(limit.value, Math.round(Math.abs(props.body.scrollLeft)));
}

let resizeFrame: number | undefined;

function measure() {
  resizeFrame = undefined;
  const viewport = props.body;
  width.value = viewport.clientWidth;
  limit.value = width.value ? Math.max(0, viewport.scrollWidth - width.value) : 0;
  rtl.value = getComputedStyle(viewport).direction === 'rtl';
  syncPosition();
}

// 增删横条会改变外层表格高度。等本轮尺寸通知结束，下一帧只测量一次最新的表体和列宽。
useResizeObserver([body, table], () => {
  resizeFrame ??= requestAnimationFrame(measure);
});
onBeforeUnmount(() => {
  if (resizeFrame !== undefined) cancelAnimationFrame(resizeFrame);
});
useEventListener(body, 'scroll', syncPosition, { passive: true });

function moveTo(value: number) {
  const viewport = props.body;
  viewport.scrollLeft = (rtl.value ? -1 : 1) * Math.max(0, Math.min(limit.value, value));
  syncPosition();
}

function onInput(event: Event) {
  moveTo((event.target as HTMLInputElement).valueAsNumber);
}
</script>

<template>
  <!-- 与当前表体同级，位于分页之前。整页滚动时只在这张表的范围内吸附。 -->
  <Teleport v-if="limit > 0 && body.parentElement" :to="body.parentElement">
    <div class="table-scrollbar" :dir="rtl ? 'rtl' : 'ltr'">
      <button
        type="button"
        :aria-label="$t('page.list.previousColumns')"
        :disabled="position === 0"
        @click="moveTo(position - width / 3)"
      >
        <IconifyIcon icon="lucide:chevron-left" class="size-4 rtl:rotate-180" />
      </button>
      <input
        type="range"
        :aria-label="$t('page.list.scrollColumns')"
        :max="limit"
        :style="{ '--thumb-size': `${(width / (width + limit)) * 100}%` }"
        :value="position"
        @input="onInput"
      />
      <button
        type="button"
        :aria-label="$t('page.list.nextColumns')"
        :disabled="position === limit"
        @click="moveTo(position + width / 3)"
      >
        <IconifyIcon icon="lucide:chevron-right" class="size-4 rtl:rotate-180" />
      </button>
    </div>
  </Teleport>
</template>

<style scoped>
.table-scrollbar {
  position: sticky;
  bottom: 0;
  z-index: 4;
  display: flex;
  flex: none;
  gap: 4px;
  align-items: center;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--card));
}

/* 不能单独隐藏原生横条的浏览器只显示原生滚动条。 */
@supports not (selector(::-webkit-scrollbar) and selector(:has(*))) {
  .table-scrollbar {
    display: none;
  }
}

.table-scrollbar button {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  cursor: pointer;

  &:disabled {
    cursor: default;
    opacity: 0.35;
  }

  &:enabled:hover {
    color: hsl(var(--primary));
  }
}

.table-scrollbar input {
  --thumb-color: hsl(var(--muted-foreground) / 60%);

  flex: 1;
  min-width: 0;
  height: 10px;
  margin: 0;
  appearance: none;
  cursor: ew-resize;
  background: hsl(var(--muted));
  border-radius: 8px;

  &:hover,
  &:focus-visible {
    --thumb-color: hsl(var(--primary));
  }

  &::-webkit-slider-thumb {
    width: max(24px, var(--thumb-size));
    height: 10px;
    appearance: none;
    background: var(--thumb-color);
    border-radius: 8px;
  }

  &::-moz-range-thumb {
    width: max(24px, var(--thumb-size));
    height: 10px;
    background: var(--thumb-color);
    border: none;
    border-radius: 8px;
  }
}
</style>
