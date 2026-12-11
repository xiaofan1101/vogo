<script lang="ts" setup>
defineOptions({ name: 'BrandArt' });
</script>

<template>
  <div aria-hidden="true" class="brand-art">
    <div class="brand-art-card"><span></span><span></span><span></span></div>
    <div class="brand-art-accent"></div>
    <div class="brand-art-chip"></div>
  </div>
</template>

<style scoped>
.brand-art {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 11;
}

.brand-art > div {
  position: absolute;
  border-radius: 18px;
}

.brand-art-card {
  inset-block: 4% 22%;
  inset-inline: 0 22%;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 9%;
  background: linear-gradient(
    145deg,
    color-mix(in srgb, var(--brand) 10%, var(--surface)),
    var(--surface)
  );
  border: 1px solid var(--border);
  box-shadow: 0 30px 60px -30px color-mix(in srgb, var(--brand) 60%, transparent);
}

.brand-art-card span {
  height: 12px;
  background: color-mix(in srgb, var(--brand) 18%, var(--surface));
  border-radius: 6px;
}

.brand-art-card span:first-child {
  width: 55%;
  background: color-mix(in srgb, var(--brand) 35%, var(--surface));
}

.brand-art-card span:last-child {
  width: 75%;
}

.brand-art-accent {
  inset-inline-end: 0;
  bottom: 0;
  width: 46%;
  height: 48%;
  background: linear-gradient(135deg, var(--brand), color-mix(in srgb, var(--brand) 55%, #fff));
  box-shadow: 0 24px 48px -20px color-mix(in srgb, var(--brand) 80%, transparent);
}

.brand-art-chip {
  inset-inline-start: 6%;
  bottom: 8%;
  width: 30%;
  height: 22%;
  background: var(--surface);
  border: 1px solid var(--border);
}
</style>
