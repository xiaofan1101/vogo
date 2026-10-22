<script lang="ts" setup>
import { computed } from 'vue';

defineOptions({ name: 'SiteLink' });

const props = defineProps<{ to: string }>();

/** 站内页面走前端路由；后台入口与外部地址使用普通链接，外部地址新窗口打开。 */
const isRoute = computed(
  () =>
    props.to.startsWith('/') &&
    !props.to.startsWith('//') &&
    !props.to.startsWith('/admin') &&
    !props.to.startsWith('/api/'),
);
const isExternal = computed(() => /^https?:\/\//.test(props.to));
</script>

<template>
  <RouterLink v-if="isRoute" :to="to"><slot></slot></RouterLink>
  <a
    v-else
    :href="to"
    :rel="isExternal ? 'noopener noreferrer' : undefined"
    :target="isExternal ? '_blank' : undefined"
    ><slot></slot></a>
</template>
