<script lang="ts" setup>
import type { DeveloperApp, DeveloperDoc } from '../../api';

import { reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { createDeveloperAppApi, getDeveloperAppsApi, getDeveloperDocsApi } from '../../api';
import { developerCopy as d } from '../../copy';
import { usePageMeta } from '../../site/page-meta';
import { formatLocalDateTime } from '../../time-text';
import { errorText, useDeveloperProfile, useFeedback } from './developer';
import DeveloperApiPicker from './DeveloperApiPicker.vue';
import DeveloperGate from './DeveloperGate.vue';
import DeveloperNav from './DeveloperNav.vue';

defineOptions({ name: 'PortalDeveloperAppsPage' });

const router = useRouter();
const { error, loading, profile, signedIn } = useDeveloperProfile();
const feedback = useFeedback();
const apps = ref<DeveloperApp[]>([]);
const docs = ref<DeveloperDoc[]>([]);
const creating = ref(false);
const saving = ref(false);
const form = reactive({ apiCodes: [] as string[], description: '', name: '', reason: '' });

usePageMeta(() => ({ name: d.myApps }));

watch(profile, async (current) => {
  apps.value = [];
  if (!current?.exists) return;
  try {
    const [appList, docList] = await Promise.all([getDeveloperAppsApi(), getDeveloperDocsApi()]);
    apps.value = appList.items;
    docs.value = docList.items;
  } catch (error_) {
    feedback.show(errorText(error_), true);
  }
});

async function create() {
  if (form.apiCodes.length === 0) {
    feedback.show(d.apiRequired, true);
    return;
  }
  saving.value = true;
  try {
    const { id } = await createDeveloperAppApi({ ...form });
    await router.push(`/developers/apps/${id}`);
  } catch (error_) {
    feedback.show(errorText(error_), true);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <h1>{{ d.myApps }}</h1>
      <p>{{ d.appsHint }}</p>
    </div>
    <DeveloperNav />
    <p
      v-if="feedback.text.value"
      class="feedback"
      :class="{ 'feedback-error': feedback.isError.value }"
      role="status"
    >
      {{ feedback.text.value }}
    </p>
    <DeveloperGate
      :error="error"
      :loading="loading"
      :profile="profile"
      require-developer
      :signed-in="signedIn"
    >
      <div class="developer-toolbar">
        <button class="primary-btn" type="button" @click="creating = !creating">
          {{ creating ? d.cancel : d.newApp }}
        </button>
      </div>
      <form v-if="creating" class="form-grid developer-form" @submit.prevent="create">
        <label>{{ d.appName }}<input v-model="form.name" maxlength="100" required /></label>
        <label>{{ d.description }}<input v-model="form.description" maxlength="500" /></label>
        <fieldset class="developer-field-wide">
          <legend>{{ d.requestAPIs }}</legend>
          <DeveloperApiPicker v-model="form.apiCodes" :docs="docs" />
        </fieldset>
        <label class="developer-field-wide">
          {{ d.requestReason }}
          <textarea v-model="form.reason" maxlength="500" rows="3"></textarea>
        </label>
        <button class="primary-btn" :disabled="saving" type="submit">{{ d.submitRequest }}</button>
      </form>
      <div class="data-table developer-apps">
        <div class="table-row table-head">
          <span>{{ d.appName }}</span>
          <span>{{ d.status }}</span>
          <span>{{ d.activeTokens }}</span>
          <span>{{ d.createdAt }}</span>
        </div>
        <RouterLink
          v-for="app in apps"
          :key="app.id"
          class="table-row"
          :to="`/developers/apps/${app.id}`"
        >
          <span>{{ app.name }}</span>
          <span>{{ d.appStates[app.status] }}</span>
          <span>{{ app.activeTokens }}</span>
          <span>{{ formatLocalDateTime(app.createdAt) }}</span>
        </RouterLink>
        <p v-if="apps.length === 0">{{ d.appsEmpty }}</p>
      </div>
    </DeveloperGate>
  </section>
</template>
