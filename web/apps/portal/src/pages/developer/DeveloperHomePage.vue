<script lang="ts" setup>
import type { DeveloperDoc } from '../../api';

import { onMounted, ref } from 'vue';

import { getDeveloperDocsApi } from '../../api';
import { developerCopy as d } from '../../copy';
import { usePageMeta } from '../../site/page-meta';
import { errorText } from './developer';
import DeveloperNav from './DeveloperNav.vue';

defineOptions({ name: 'PortalDeveloperHomePage' });

const docs = ref<DeveloperDoc[]>([]);
const loading = ref(true);
const failure = ref('');
const steps = [d.step1, d.step2, d.step3, d.step4];

usePageMeta(() => ({ name: d.title }));

onMounted(async () => {
  try {
    const { items } = await getDeveloperDocsApi();
    docs.value = items;
  } catch (error) {
    failure.value = errorText(error);
  } finally {
    loading.value = false;
  }
});
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <h1>{{ d.title }}</h1>
      <p>{{ d.intro }}</p>
    </div>
    <DeveloperNav />
    <p v-if="failure" class="empty-state" role="alert">{{ failure }}</p>
    <template v-else>
      <ol class="developer-steps">
        <li v-for="step in steps" :key="step">{{ step }}</li>
      </ol>
      <h2 class="developer-heading">{{ d.docs }}</h2>
      <div class="news-list" :aria-busy="loading">
        <RouterLink
          v-for="doc in docs"
          :key="doc.code"
          class="news-card"
          :to="`/developers/docs/${encodeURIComponent(doc.code)}`"
        >
          <small>{{ doc.serviceName }}</small>
          <h3>{{ doc.name }}</h3>
          <p dir="ltr">
            <code>{{ doc.method }} {{ doc.path }}</code>
          </p>
        </RouterLink>
      </div>
      <p v-if="!loading && docs.length === 0" class="empty-state">{{ d.docsEmpty }}</p>
    </template>
  </section>
</template>
