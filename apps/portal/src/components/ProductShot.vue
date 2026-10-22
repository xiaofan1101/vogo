<script lang="ts" setup>
defineOptions({ name: 'ProductShot' });

defineProps<{ alt: string; src: string }>();
</script>

<template>
  <figure class="product-shot">
    <div aria-hidden="true" class="product-shot-bar"><i></i><i></i><i></i></div>
    <img :alt="alt" loading="lazy" :src="src" />
  </figure>
</template>

<style scoped>
.product-shot {
  margin: 0;
  overflow: hidden;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 12px;
  box-shadow: 0 30px 60px -24px rgb(15 23 42 / 35%);
}

.product-shot-bar {
  display: flex;
  gap: 6px;
  align-items: center;
  height: 30px;
  padding: 0 12px;
  border-bottom: 1px solid var(--border);
}

.product-shot-bar i {
  width: 9px;
  height: 9px;
  background: var(--border);
  border-radius: 50%;
}

.product-shot img {
  display: block;
  width: 100%;
  height: auto;
}
</style>
