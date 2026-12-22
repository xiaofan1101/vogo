<script lang="ts" setup>
import { ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { getDeveloperDocApi } from '../../api';
import SafeMarkdown from '../../components/SafeMarkdown.vue';
import { developerCopy as d } from '../../copy';
import { usePageMeta } from '../../site/page-meta';
import { errorText } from './developer';
import DeveloperNav from './DeveloperNav.vue';

defineOptions({ name: 'PortalDeveloperDocPage' });

const route = useRoute();
const markdown = ref('');
const failure = ref('');

usePageMeta(() => ({ name: d.docs }));

watch(
  () => String(route.params.code ?? ''),
  async (code) => {
    markdown.value = '';
    failure.value = '';
    try {
      const result = await getDeveloperDocApi(code);
      // 在两份文档之间快速切换时，只显示当前地址对应的那一份。
      if (String(route.params.code ?? '') === code) markdown.value = result.markdown;
    } catch (error) {
      failure.value = errorText(error);
    }
  },
  { immediate: true },
);
</script>

<template>
  <section class="page">
    <DeveloperNav />
    <RouterLink class="secondary-btn developer-back" to="/developers">{{
      d.backToDocs
    }}</RouterLink>
    <p v-if="failure" class="empty-state" role="alert">{{ failure }}</p>
    <SafeMarkdown v-else-if="markdown" class="news-detail" :content="markdown" />
  </section>
</template>
