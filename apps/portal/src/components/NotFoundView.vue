<script lang="ts" setup>
import { copy } from '../copy';

defineOptions({ name: 'NotFoundView' });
</script>

<!-- 404 视图：显示在当前模板的布局里，颜色取模板的主题变量。未匹配的路由和不存在的文章、文档共用。 -->
<template>
  <section class="page not-found" data-not-found>
    <p class="not-found-code" aria-hidden="true">404</p>
    <h1>{{ copy.notFound }}</h1>
    <p class="not-found-hint">{{ copy.notFoundHint }}</p>
    <RouterLink class="primary-btn" to="/">{{ copy.backHome }}</RouterLink>
  </section>
</template>
