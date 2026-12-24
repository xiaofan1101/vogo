<script lang="ts" setup>
import type { ShowcaseItem } from '../../site/types';

import { nextTick, ref, useId } from 'vue';

import BrandArt from '../../components/BrandArt.vue';
import ProductShot from '../../components/ProductShot.vue';
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';

defineOptions({ name: 'CleanShowcase' });

const props = defineProps<{ items: ShowcaseItem[] }>();

const id = useId();
const active = ref(0);
const tabList = ref<HTMLElement>();

async function focusTab(index: number) {
  active.value = (index + props.items.length) % props.items.length;
  await nextTick();
  tabList.value?.querySelector<HTMLElement>('[aria-selected="true"]')?.focus();
}

/** 左右键按视觉方向移动：从右往左的语言里，右键是上一个。 */
function onKeydown(event: KeyboardEvent) {
  const forward = document.documentElement.dir === 'rtl' ? -1 : 1;
  const targets: Record<string, number> = {
    ArrowLeft: active.value - forward,
    ArrowRight: active.value + forward,
    End: props.items.length - 1,
    Home: 0,
  };
  const target = targets[event.key];
  if (target === undefined) return;
  event.preventDefault();
  void focusTab(target);
}
</script>

<template>
  <div class="tc-showcase">
    <div v-if="items.length > 1" ref="tabList" class="tc-tabs" role="tablist" @keydown="onKeydown">
      <button
        v-for="(item, index) in items"
        :id="`${id}-tab-${index}`"
        :key="index"
        :aria-controls="`${id}-panel-${index}`"
        :aria-selected="index === active"
        role="tab"
        :tabindex="index === active ? 0 : -1"
        type="button"
        @click="active = index"
      >
        {{ item.kicker || item.title }}
      </button>
    </div>
    <!-- 所有面板叠在同一格里，只切换可见性：高度取最高的一个，切换时页面不跳，图片也提前加载。 -->
    <div class="tc-panels">
      <div
        v-for="(item, index) in items"
        :id="`${id}-panel-${index}`"
        :key="index"
        :aria-labelledby="items.length > 1 ? `${id}-tab-${index}` : undefined"
        class="tc-panel"
        :class="{ 'is-active': index === active }"
        :role="items.length > 1 ? 'tabpanel' : undefined"
      >
        <div class="tc-panel-copy">
          <h3>{{ item.title }}</h3>
          <p v-if="item.description">{{ item.description }}</p>
          <dl v-if="item.points?.length" class="tc-panel-points">
            <div v-for="point in item.points" :key="point.title">
              <dt>{{ point.title }}</dt>
              <dd v-if="point.text">{{ point.text }}</dd>
            </div>
          </dl>
          <SiteLink v-if="item.link" class="tc-more" :to="item.link.url">
            {{ item.link.text }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tc-panel-visual">
          <ProductShot v-if="item.image" :alt="item.title" :src="item.image" />
          <BrandArt v-else :variant="index" />
        </div>
      </div>
    </div>
  </div>
</template>
