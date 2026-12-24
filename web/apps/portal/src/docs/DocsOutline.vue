<script lang="ts" setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { copy } from '../copy';

defineOptions({ name: 'DocsOutline' });

/** container 是正文所在的元素；content 变化时重新收集标题。 */
const props = defineProps<{ container?: HTMLElement; content: string }>();

/** 标题离视口顶部这么近时算「正在读这一节」：页头高度加一点余量。 */
const ACTIVE_OFFSET_PX = 120;

interface Heading {
  id: string;
  level: number;
  text: string;
}

const headings = ref<Heading[]>([]);
const activeId = ref('');

function targets() {
  return [...(props.container?.querySelectorAll<HTMLElement>('h2[id], h3[id]') ?? [])];
}

function updateActive() {
  const elements = targets();
  const passed = elements.filter(
    (element) => element.getBoundingClientRect().top <= ACTIVE_OFFSET_PX,
  );
  activeId.value = (passed.at(-1) ?? elements[0])?.id ?? '';
}

async function collect() {
  await nextTick();
  headings.value = targets().map((element) => ({
    id: element.id,
    level: Number(element.tagName.slice(1)),
    text: element.textContent,
  }));
  updateActive();
}

watch(() => [props.container, props.content], collect, { immediate: true });
onMounted(() => window.addEventListener('scroll', updateActive, { passive: true }));
onBeforeUnmount(() => window.removeEventListener('scroll', updateActive));
</script>

<template>
  <nav v-if="headings.length" class="docs-outline" :aria-label="copy.docsOutline">
    <p>{{ copy.docsOutline }}</p>
    <a
      v-for="heading in headings"
      :key="heading.id"
      :aria-current="heading.id === activeId ? 'location' : undefined"
      :class="{ 'is-sub': heading.level === 3 }"
      :href="`#${heading.id}`"
    >
      {{ heading.text }}
    </a>
  </nav>
</template>
