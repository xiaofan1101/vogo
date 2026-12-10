<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { $t } from '#/locales';
import { useAuthStore } from '#/store';
defineOptions({ name: 'IdentityCallback' });
const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const failed = ref(false);
onMounted(async () => {
  const code = String(route.query.code || route.query.authCode || '');
  const state = String(route.query.state || '');
  // Authorization codes are not kept in browser history or forwarded to subsequent routes.
  history.replaceState(
    history.state,
    '',
    `${location.origin}${import.meta.env.BASE_URL}auth/identity-callback`,
  );
  try {
    if (!code || !state) throw new Error('invalid callback');
    await auth.authIdentityLogin({ code, state });
  } catch {
    failed.value = true;
  }
});
</script>
<template>
  <a-result
    v-if="failed"
    status="error"
    :title="$t('identity.loginFailed')"
    :sub-title="$t('identity.loginFailedHint')"
  >
    <template #extra>
      <a-button type="primary" @click="router.replace('/auth/login')">
        {{ $t('identity.backToLogin') }}
      </a-button>
    </template> </a-result
  ><a-spin v-else :tip="$t('identity.loggingIn')"><div style="height: 160px"></div></a-spin>
</template>
