<script lang="ts" setup>
import NotFoundView from '../components/NotFoundView.vue';
import { notFoundPage, usePageMeta } from '../site/page-meta';

defineOptions({ name: 'PortalNotFoundPage' });

usePageMeta(notFoundPage);
</script>

<template>
  <NotFoundView />
</template>
