<script lang="ts" setup>
import type { LegalDocument, LegalKind } from '../api';

import { computed, ref, watch } from 'vue';

import { getLegalDocumentApi } from '../api';
import SafeMarkdown from '../components/SafeMarkdown.vue';
import { copy, interpolate } from '../copy';
import { portalLanguage } from '../locales/language';
import { usePageMeta } from '../site/page-meta';

defineOptions({ name: 'PortalLegalPage' });

const props = defineProps<{ kind: LegalKind }>();

const legal = ref<LegalDocument>();
const failed = ref(false);
// 版本是正文的最后修改时间（UTC），按浏览器所在时区显示日期，日期写法跟门户语言（不跟浏览器的区域设置）。
const updatedAt = computed(() =>
  legal.value ? new Date(legal.value.version).toLocaleDateString(portalLanguage) : '',
);

const FALLBACK_TITLES: Record<LegalKind, string> = {
  developer: copy.developerAgreement,
  privacy: copy.privacyPolicy,
  terms: copy.userAgreement,
};
usePageMeta(() => ({ name: legal.value?.title || FALLBACK_TITLES[props.kind] }));

watch(
  () => props.kind,
  async (kind) => {
    legal.value = undefined;
    failed.value = false;
    try {
      const result = await getLegalDocumentApi(kind);
      // 在两份协议之间快速切换时，只显示当前页面对应的那一份。
      if (props.kind === kind) legal.value = result;
    } catch {
      if (props.kind === kind) failed.value = true;
    }
  },
  { immediate: true },
);
</script>

<template>
  <section class="page">
    <SafeMarkdown v-if="legal" class="news-detail" :content="legal.content">
      <h1>{{ legal.title }}</h1>
      <small>{{ interpolate(copy.legalUpdatedAt, { date: updatedAt }) }}</small>
    </SafeMarkdown>
    <p v-else-if="failed" class="empty-state">{{ copy.legalUnavailable }}</p>
  </section>
</template>
