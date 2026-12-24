<script lang="ts" setup>
import { computed } from 'vue';

defineOptions({ name: 'BrandArt' });

const props = withDefaults(defineProps<{ variant?: number }>(), { variant: 0 });

const CELL = 100;
const COLUMNS = 8;

/**
 * 没有配图时的兜底图形：同一套方格里放不同形状的色块，颜色都由品牌色调出。
 * 每格两个字符：形状（`#` 方块、`o` 圆、`a`–`d` 圆角朝四个方向的四分之一圆、`.` 留空）和深浅（1–4）。
 */
const ROWS = [
  '.. a1 #2 b3 .. o2 #1 b1',
  'a2 #3 c1 #4 b2 #1 d3 ..',
  '#1 d2 o4 a1 #3 c2 a4 #2',
  'c3 .. #2 b1 d4 #2 .. a1',
  '.. a4 d1 #3 .. b2 #3 c2',
];

const PATHS: Record<string, string> = {
  '#': 'M0 0h100v100H0z',
  a: 'M100 0v100H0A100 100 0 0 1 100 0z',
  b: 'M0 0a100 100 0 0 1 100 100H0z',
  c: 'M0 0h100v100A100 100 0 0 1 0 0z',
  d: 'M0 0h100A100 100 0 0 1 0 100z',
  o: 'M50 0a50 50 0 0 1 0 100a50 50 0 0 1 0-100z',
};

/** variant 不同时整体错开几列、几行，并排出现的图形不会一模一样。 */
const cells = computed(() =>
  ROWS.flatMap((_, y) => {
    const row = (ROWS[(y + props.variant) % ROWS.length] ?? '').split(' ');
    return row.flatMap((_token, x) => {
      const [shape, tone] = row[(x + props.variant * 3) % COLUMNS] ?? '';
      if (!shape || shape === '.') return [];
      return [
        {
          key: `${x}-${y}`,
          path: PATHS[shape],
          tone: `is-tone-${tone}`,
          transform: `translate(${x * CELL} ${y * CELL})`,
        },
      ];
    });
  }),
);
</script>

<template>
  <svg
    aria-hidden="true"
    class="brand-art"
    preserveAspectRatio="xMidYMid slice"
    :viewBox="`0 0 ${COLUMNS * CELL} ${ROWS.length * CELL}`"
  >
    <path
      v-for="cell in cells"
      :key="cell.key"
      :class="cell.tone"
      :d="cell.path"
      :transform="cell.transform"
    />
  </svg>
</template>

<style scoped>
.brand-art {
  display: block;
  width: 100%;
  aspect-ratio: 8 / 5;
}

.is-tone-1 {
  fill: color-mix(in srgb, var(--brand) 14%, var(--art-base, var(--surface)));
}

.is-tone-2 {
  fill: color-mix(in srgb, var(--brand) 32%, var(--art-base, var(--surface)));
}

.is-tone-3 {
  fill: color-mix(in srgb, var(--brand) 60%, var(--art-base, var(--surface)));
}

.is-tone-4 {
  fill: var(--brand);
}
</style>
