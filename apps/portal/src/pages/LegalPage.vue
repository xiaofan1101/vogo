<script lang="ts" setup>
import type { LegalDocument, LegalKind } from '../api';

import { computed, ref, watch } from 'vue';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';
import { getLegalDocumentApi } from '../api';
import { copy, interpolate } from '../copy';
import { usePageMeta } from '../site/page-meta';

defineOptions({ name: 'PortalLegalPage' });

const props = defineProps<{ kind: LegalKind }>();

const legal = ref<LegalDocument>();
const failed = ref(false);
// 正文由租户在后台编辑，与官网文章一样先转义原始 HTML 再渲染。
const html = computed(() => renderSafeMarkdown(legal.value?.content || ''));
// 版本是正文的最后修改时间（UTC），按浏览器所在时区显示日期。
const updatedAt = computed(() =>
  legal.value ? new Date(legal.value.version).toLocaleDateString() : '',
);

usePageMeta(() => ({
  name: legal.value?.title || (props.kind === 'terms' ? copy.userAgreement : copy.privacyPolicy),
}));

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
    <article v-if="legal" class="news-detail markdown-body">
      <h1>{{ legal.title }}</h1>
      <small>{{ interpolate(copy.legalUpdatedAt, { date: updatedAt }) }}</small>
      <div v-html="html"></div>
    </article>
    <p v-else-if="failed" class="empty-state">{{ copy.legalUnavailable }}</p>
  </section>
</template>
