<script lang="ts" setup>
import type { ProfilingApi } from '#/api/profiling';

import { computed, ref, watch } from 'vue';

import {
  flameColor,
  formatPercent,
  formatSampleValue,
  layoutFlame,
  shortFunctionName,
  t,
} from './options';

defineOptions({ name: 'ProfilingFlameGraph' });

const props = defineProps<{ root: ProfilingApi.FlameNode; unit: string }>();

const ROW_HEIGHT = 22;

/** 当前放大到的节点和它的上级（从总量开始），点击方块放大，点上级回到那一层。 */
const path = ref<ProfilingApi.FlameNode[]>([props.root]);
const hovered = ref<ProfilingApi.FlameNode>();

watch(
  () => props.root,
  (root) => {
    path.value = [root];
    hovered.value = undefined;
  },
);

const focus = computed(() => path.value[path.value.length - 1] ?? props.root);
const rects = computed(() => layoutFlame(focus.value));
const height = computed(() => {
  let maxDepth = 0;
  for (const rect of rects.value) maxDepth = Math.max(maxDepth, rect.depth);
  return (maxDepth + 1) * ROW_HEIGHT;
});

function zoom(node: ProfilingApi.FlameNode, depth: number) {
  if (depth === 0) return;
  // 放大到的节点在当前根下面第 depth 层：沿路径找出它的上级再接上它。
  const chain: ProfilingApi.FlameNode[] = [];
  const find = (current: ProfilingApi.FlameNode): boolean => {
    if (current === node) return true;
    for (const child of current.children ?? []) {
      if (find(child)) {
        chain.unshift(child);
        return true;
      }
    }
    return false;
  };
  if (find(focus.value)) {
    path.value = [...path.value, ...chain];
  }
}

function zoomTo(index: number) {
  path.value = path.value.slice(0, index + 1);
}

function describe(node: ProfilingApi.FlameNode) {
  return t('flameTooltip', {
    percent: formatPercent(node.value, props.root.value),
    value: formatSampleValue(node.value, props.unit),
  });
}
</script>

<template>
  <div class="flex flex-col gap-2" data-test="profiling-flame">
    <div class="flex min-h-[22px] flex-wrap items-center gap-1 text-xs">
      <template v-for="(node, index) in path" :key="index">
        <span v-if="index > 0" class="text-muted-foreground">/</span>
        <a
          v-if="index < path.length - 1"
          class="max-w-[260px] truncate"
          data-test="profiling-flame-crumb"
          @click="zoomTo(index)"
        >
          {{ index === 0 ? t('flameAll') : shortFunctionName(node.name) }}
        </a>
        <span v-else class="max-w-[360px] truncate font-medium">
          {{ index === 0 ? t('flameAll') : shortFunctionName(node.name) }}
        </span>
      </template>
    </div>
    <div
      class="min-h-[40px] rounded border border-border px-2 py-1 text-xs"
      data-test="profiling-flame-detail"
    >
      <template v-if="hovered">
        <div class="break-all font-mono">
          {{ hovered === root ? t('flameAll') : hovered.name }}
        </div>
        <div class="text-muted-foreground">{{ describe(hovered) }}</div>
      </template>
      <span v-else class="text-muted-foreground">{{ t('flameHint') }}</span>
    </div>
    <div class="relative w-full overflow-hidden" dir="ltr" :style="{ height: `${height}px` }">
      <div
        v-for="rect in rects"
        :key="rect.key"
        class="absolute cursor-pointer overflow-hidden whitespace-nowrap border-b border-r border-white/70 px-1 text-[11px] leading-[22px] text-neutral-900 hover:brightness-90"
        data-test="profiling-flame-rect"
        :style="{
          background: rect.depth === 0 ? 'hsl(30 20% 82%)' : flameColor(rect.node.name),
          height: `${ROW_HEIGHT}px`,
          left: `${rect.x * 100}%`,
          top: `${rect.depth * ROW_HEIGHT}px`,
          width: `${rect.width * 100}%`,
        }"
        @click="zoom(rect.node, rect.depth)"
        @mouseenter="hovered = rect.node"
        @mouseleave="hovered = undefined"
      >
        {{
          rect.depth === 0 && path.length === 1 ? t('flameAll') : shortFunctionName(rect.node.name)
        }}
      </div>
    </div>
  </div>
</template>
