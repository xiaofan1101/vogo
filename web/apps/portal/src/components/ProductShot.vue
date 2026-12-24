<script lang="ts" setup>
defineOptions({ name: 'ProductShot' });

withDefaults(defineProps<{ alt: string; eager?: boolean; src: string }>(), { eager: false });
</script>

<template>
  <figure class="product-shot">
    <img :alt="alt" :loading="eager ? 'eager' : 'lazy'" :src="src" />
  </figure>
</template>

<style scoped>
.product-shot {
  margin: 0;
  overflow: hidden;
  background: var(--surface);
  border-radius: 12px;
  box-shadow:
    0 0 0 1px rgb(15 23 42 / 10%),
    0 2px 6px rgb(15 23 42 / 8%),
    0 32px 64px -28px rgb(15 23 42 / 45%);
}

/* 图片加载前按 16:10 预留高度，加载后用图片自己的比例；不预留的话，跳到页内锚点后会被晚到的图片顶走。 */
.product-shot img {
  display: block;
  width: 100%;
  height: auto;
  aspect-ratio: auto 16 / 10;
}
</style>
