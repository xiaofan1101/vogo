<script lang="ts" setup>
import type { LegalVersions } from '../api';

import { onMounted, ref } from 'vue';

import { getLegalVersionsApi } from '../api';
import { copy } from '../copy';

defineOptions({ name: 'LegalConsent' });

// 会员是否勾选同意，以及展示同意选项时读取的协议版本。版本随注册请求提交，页面打开后协议被修改过时服务端拒绝注册。
const agreed = defineModel<boolean>('agreed', { default: false });
const versions = defineModel<LegalVersions | undefined>('versions');
const failed = ref(false);

onMounted(async () => {
  try {
    versions.value = await getLegalVersionsApi();
  } catch {
    failed.value = true;
  }
});
</script>

<template>
  <div class="legal-consent">
    <!-- 每段文字单独成元素：元素之间的换行在编译时去掉，中文「同意」和《用户协议》之间不会多出空格。
      协议在新标签页打开，注册表单里已填写的内容不会丢失。 -->
    <label>
      <input v-model="agreed" :disabled="!versions" type="checkbox" />
      <span>
        <span>{{ copy.legalConsent }}</span>
        <a href="/legal/terms" rel="noopener" target="_blank">{{ copy.legalConsentTerms }}</a>
        <span>{{ copy.legalConsentJoin }}</span>
        <a href="/legal/privacy" rel="noopener" target="_blank">{{ copy.legalConsentPrivacy }}</a>
      </span>
    </label>
    <p v-if="failed" class="legal-consent-error" role="alert">{{ copy.legalUnavailable }}</p>
  </div>
</template>

<style scoped>
.legal-consent {
  margin-top: 12px;
}

.legal-consent label {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  font-size: 14px;
  line-height: 1.6;
  cursor: pointer;
}

/* 注册表单给输入框设置了宽高和边距，复选框不沿用。 */
.legal-consent input {
  flex: none;
  width: auto;
  height: auto;
  padding: 0;
  margin: 5px 0 0;
}

.legal-consent a {
  color: var(--brand-text, var(--brand));
}

.legal-consent-error {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--danger);
}
</style>
