<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

defineOptions({ name: 'CmsSiteTemplateThumb' });

defineProps<{ color: string; template: CmsSiteApi.SiteTemplate }>();
</script>

<template>
  <div
    aria-hidden="true"
    class="thumb"
    :class="[`thumb-${template}`]"
    :style="{ '--brand': color }"
  >
    <div class="thumb-header">
      <i class="thumb-logo"></i>
      <span class="thumb-nav"><i></i><i></i><i></i></span>
      <i class="thumb-pill"></i>
    </div>
    <div class="thumb-hero">
      <div class="thumb-copy">
        <i class="thumb-line is-title"></i>
        <i class="thumb-line"></i>
        <i class="thumb-line is-short"></i>
        <i class="thumb-pill is-action"></i>
      </div>
      <div class="thumb-visual"><i></i><i></i><i></i><i></i></div>
    </div>
  </div>
</template>

<style scoped>
.thumb {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 132px;
  padding: 10px 12px;
  overflow: hidden;
  border-radius: 8px;
}

.thumb i {
  display: block;
}

.thumb-header {
  display: flex;
  gap: 8px;
  align-items: center;
}

.thumb-logo {
  width: 12px;
  height: 12px;
  background: var(--brand);
  border-radius: 4px;
}

.thumb-nav {
  display: flex;
  flex: 1;
  gap: 5px;
}

.thumb-nav i {
  width: 14px;
  height: 3px;
  background: currentcolor;
  border-radius: 2px;
  opacity: 0.25;
}

.thumb-pill {
  width: 26px;
  height: 9px;
  background: var(--brand);
  border-radius: 999px;
}

.thumb-hero {
  display: flex;
  flex: 1;
  gap: 10px;
  min-height: 0;
}

.thumb-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 5px;
  justify-content: center;
}

.thumb-line {
  width: 90%;
  height: 4px;
  background: currentcolor;
  border-radius: 2px;
  opacity: 0.2;
}

.thumb-line.is-title {
  width: 100%;
  height: 7px;
  opacity: 0.75;
}

.thumb-line.is-short {
  width: 60%;
}

.thumb-pill.is-action {
  width: 34px;
  height: 11px;
  margin-top: 4px;
}

.thumb-visual {
  flex: 1.1;
  border-radius: 6px;
}

/* 深色首屏带品牌色光晕，产品图在一侧 */
.thumb-clean {
  color: #fff;
  background:
    radial-gradient(
      circle at 82% 45%,
      color-mix(in srgb, var(--brand) 85%, transparent),
      transparent 58%
    ),
    #0a0d15;
}

.thumb-clean .thumb-visual {
  background: rgb(18 21 28 / 90%);
  border: 1px solid rgb(255 255 255 / 22%);
  transform: perspective(400px) rotateY(-14deg);
}

.thumb-clean .thumb-visual i,
.thumb-gradient .thumb-visual i {
  display: none;
}

.thumb-gradient {
  color: #1e1b4b;
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--brand) 16%, #fff),
    color-mix(in srgb, var(--brand) 6%, #e0f2fe)
  );
}

.thumb-gradient .thumb-hero {
  flex-direction: column;
  gap: 8px;
  align-items: center;
}

.thumb-gradient .thumb-copy {
  flex: none;
  align-items: center;
  width: 70%;
}

.thumb-gradient .thumb-visual {
  width: 80%;
  background: #fff;
  border-radius: 6px 6px 0 0;
  box-shadow: 0 -2px 12px color-mix(in srgb, var(--brand) 25%, transparent);
}

.thumb-midnight {
  color: #f8fafc;
  background:
    radial-gradient(
      circle at 75% 0,
      color-mix(in srgb, var(--brand) 45%, transparent),
      transparent 60%
    ),
    #07090d;
}

.thumb-midnight .thumb-visual {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px;
}

.thumb-midnight .thumb-visual i {
  background: rgb(255 255 255 / 8%);
  border: 1px solid rgb(255 255 255 / 12%);
  border-radius: 4px;
}

.thumb-midnight .thumb-visual i:first-child {
  background: color-mix(in srgb, var(--brand) 35%, transparent);
}
</style>
