<script lang="ts" setup>
import { computed } from 'vue';

defineOptions({ name: 'SiteLink' });

const props = defineProps<{ external?: boolean; to: string }>();

const target = computed(() => props.to.trim());
const isSitePath = computed(
  () =>
    target.value.startsWith('/') && !target.value.startsWith('//') && !target.value.includes('\\'),
);
const isExternal = computed(() => /^https?:\/\/[^\s/]/i.test(target.value));
/** 外部地址或被标记为外部的菜单在新窗口打开。 */
const newTab = computed(() => isExternal.value || props.external);
/** 站内页面走前端路由；后台入口与接口路径使用普通链接。 */
const isRoute = computed(
  () =>
    isSitePath.value &&
    !props.external &&
    !target.value.startsWith('/admin') &&
    !target.value.startsWith('/api/'),
);
</script>

<template>
  <RouterLink v-if="isRoute" :to="target"><slot></slot></RouterLink>
  <a
    v-else-if="isSitePath || isExternal"
    :href="target"
    :rel="newTab ? 'noopener noreferrer' : undefined"
    :target="newTab ? '_blank' : undefined"
    ><slot></slot
  ></a>
  <!-- 不在白名单内的地址（如 javascript:、data:、协议相对地址）只显示文字，不生成链接。 -->
  <span v-else><slot></slot></span>
</template>
