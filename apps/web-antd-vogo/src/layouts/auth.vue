<script lang="ts" setup>
import { computed } from 'vue';

import { AuthPageLayout } from '@vben/layouts';
import { preferences } from '@vben/preferences';

import { tenantBrand } from '#/composables/use-tenant-brand';
import { $t } from '#/locales';

const appName = computed(() => preferences.app.name);
const logo = computed(() => preferences.logo.source);
const logoDark = computed(() => preferences.logo.sourceDark);
// 租户设置的登录页标语和配图，没设置时使用内置的。
const pageTitle = computed(() => tenantBrand.value?.loginSlogan || $t('authentication.pageTitle'));
const sloganImage = computed(() => tenantBrand.value?.loginImage ?? '');
</script>

<template>
  <AuthPageLayout
    :app-name="appName"
    :logo="logo"
    :logo-dark="logoDark"
    :page-description="$t('authentication.pageDesc')"
    :page-title="pageTitle"
    :slogan-image="sloganImage"
  >
    <!-- 自定义工具栏 -->
    <!-- <template #toolbar></template> -->
  </AuthPageLayout>
</template>
