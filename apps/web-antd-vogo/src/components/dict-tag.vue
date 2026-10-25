<script setup lang="ts">
import { computed } from 'vue';

import { dictLabel, useDictOptions } from '#/composables/use-dict-options';

defineOptions({ name: 'DictTag' });

const props = defineProps<{
  type: string;
  value?: null | number | string;
}>();

const options = useDictOptions(() => props.type);
const option = computed(() =>
  options.value.find((item) => item.value === String(props.value ?? '')),
);
// listClass 保存 Ant Design 标签颜色（如 blue、green），default 表示不着色。
const color = computed(() => {
  const listClass = option.value?.listClass;
  return listClass && listClass !== 'default' ? listClass : undefined;
});
</script>

<template>
  <a-tag v-if="option" :class="option.cssClass || undefined" :color="color">
    {{ dictLabel(option.label) }}
  </a-tag>
  <span v-else>{{ value ?? '' }}</span>
</template>
