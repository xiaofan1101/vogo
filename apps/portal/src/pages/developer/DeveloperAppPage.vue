<script lang="ts" setup>
import type { DeveloperApp, DeveloperDoc } from '../../api';

import { computed, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import {
  deleteDeveloperAppApi,
  getDeveloperAppApi,
  getDeveloperDocsApi,
  requestDeveloperAppAPIsApi,
  updateDeveloperAppApi,
} from '../../api';
import { copy, developerCopy as d } from '../../copy';
import { usePageMeta } from '../../site/page-meta';
import { errorText, parseAllowlist, useDeveloperProfile, useFeedback } from './developer';
import DeveloperApiPicker from './DeveloperApiPicker.vue';
import DeveloperAppUsage from './DeveloperAppUsage.vue';
import DeveloperGate from './DeveloperGate.vue';
import DeveloperNav from './DeveloperNav.vue';
import DeveloperTokens from './DeveloperTokens.vue';

defineOptions({ name: 'PortalDeveloperAppPage' });

const route = useRoute();
const router = useRouter();
const { agreementCurrent, error, loading, profile, signedIn } = useDeveloperProfile();
const feedback = useFeedback();
const app = ref<DeveloperApp>();
const docs = ref<DeveloperDoc[]>([]);
const editing = ref(false);
const requesting = ref(false);
const confirmingDelete = ref(false);
const editForm = reactive({ allowlist: '', description: '', name: '' });
const requestForm = reactive({ apiCodes: [] as string[], reason: '' });
const appId = computed(() => String(route.params.id ?? ''));
const apiName = (code: string) => docs.value.find((doc) => doc.code === code)?.name || code;
// 已授权和审批中的接口不能重复申请。
const unavailableCodes = computed(() => [
  ...(app.value?.apiCodes ?? []),
  ...(app.value?.pendingApiCodes ?? []),
]);
const canIssue = computed(() => app.value?.status === 'active' && agreementCurrent.value);
const scopeText = computed(() => {
  const current = app.value;
  if (!current) return '';
  return [
    current.configAppName,
    current.configEnvironmentName,
    current.namespaceScopes.join(', '),
    current.jobName,
  ]
    .filter(Boolean)
    .join(' / ');
});

usePageMeta(() => ({ name: app.value?.name || d.myApps }));

async function load() {
  try {
    const [detail, docList] = await Promise.all([
      getDeveloperAppApi(appId.value),
      getDeveloperDocsApi(),
    ]);
    app.value = detail;
    docs.value = docList.items;
  } catch (error_) {
    feedback.show(errorText(error_), true);
  }
}
watch([profile, appId], ([current]) => {
  app.value = undefined;
  if (current?.exists && current.status === 1) void load();
});

function startEdit() {
  const current = app.value;
  if (!current) return;
  Object.assign(editForm, {
    allowlist: current.ipAllowlist.join('\n'),
    description: current.description,
    name: current.name,
  });
  editing.value = true;
}
async function saveEdit() {
  try {
    await updateDeveloperAppApi({
      description: editForm.description,
      id: appId.value,
      ipAllowlist: parseAllowlist(editForm.allowlist),
      name: editForm.name,
    });
    editing.value = false;
    feedback.show(copy.profileSaved);
    await load();
  } catch (error_) {
    feedback.show(errorText(error_), true);
  }
}
async function submitRequest() {
  if (requestForm.apiCodes.length === 0) {
    feedback.show(d.apiRequired, true);
    return;
  }
  try {
    await requestDeveloperAppAPIsApi({ id: appId.value, ...requestForm });
    Object.assign(requestForm, { apiCodes: [], reason: '' });
    requesting.value = false;
    feedback.show(d.requestSubmitted);
    await load();
  } catch (error_) {
    feedback.show(errorText(error_), true);
  }
}
async function removeApp() {
  if (!confirmingDelete.value) {
    confirmingDelete.value = true;
    return;
  }
  try {
    await deleteDeveloperAppApi(appId.value);
    await router.push('/developers/apps');
  } catch (error_) {
    feedback.show(errorText(error_), true);
  }
}
</script>

<template>
  <section class="page">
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
      <template v-if="app && profile">
        <div class="developer-toolbar">
          <div class="page-heading">
            <h1>{{ app.name }}</h1>
            <p>{{ d.appStates[app.status] }}</p>
          </div>
          <span class="developer-actions">
            <button class="secondary-btn" type="button" @click="startEdit">{{ d.edit }}</button>
            <button class="secondary-btn" type="button" @click="removeApp">
              {{ confirmingDelete ? d.deleteConfirm : d.deleteApp }}
            </button>
          </span>
        </div>
        <p v-if="app.status === 'pending'" class="empty-state">{{ d.pendingHint }}</p>
        <p v-else-if="app.status === 'rejected'" class="empty-state" role="alert">
          {{ d.rejectedHint }} {{ app.reviewRemark }}
        </p>
        <p v-else-if="app.status === 'disabled'" class="empty-state" role="alert">
          {{ d.disabledHint }}
        </p>
        <p v-if="!agreementCurrent" class="empty-state" role="alert">
          {{ d.agreementUpdated }}
          <RouterLink to="/developers/profile">{{ d.profile }}</RouterLink>
        </p>
        <form v-if="editing" class="form-grid developer-form" @submit.prevent="saveEdit">
          <label>{{ d.appName }}<input v-model="editForm.name" maxlength="100" required /></label>
          <label>{{ d.description }}<input v-model="editForm.description" maxlength="500" /></label>
          <label class="developer-field-wide">
            {{ d.ipAllowlist }}
            <textarea v-model="editForm.allowlist" dir="ltr" rows="4"></textarea>
            <small>{{ app.ipAllowlistRequired ? d.ipAllowlistRequired : d.ipAllowlistHelp }}</small>
          </label>
          <div class="developer-toolbar developer-field-wide">
            <button class="secondary-btn" type="button" @click="editing = false">
              {{ d.cancel }}
            </button>
            <button class="primary-btn" type="submit">{{ copy.save }}</button>
          </div>
        </form>
        <dl class="developer-facts">
          <dt>{{ d.grantedAPIs }}</dt>
          <dd>{{ app.apiCodes.map(apiName).join(', ') || '—' }}</dd>
          <template v-if="app.pendingApiCodes.length">
            <dt>{{ d.pendingAPIs }}</dt>
            <dd>{{ app.pendingApiCodes.map(apiName).join(', ') }}</dd>
          </template>
          <dt>{{ d.scope }}</dt>
          <dd>{{ scopeText || '—' }}</dd>
          <dt>{{ d.ipAllowlist }}</dt>
          <dd dir="ltr">{{ app.ipAllowlist.join(', ') || d.anySource }}</dd>
          <dt>{{ d.rateLimit }}</dt>
          <dd>{{ app.rateLimitPerMinute }}</dd>
          <dt>{{ d.dailyQuota }}</dt>
          <dd>{{ app.dailyQuota || d.unlimited }}</dd>
        </dl>
        <section class="developer-section">
          <div class="developer-toolbar">
            <h2>{{ d.requestAPIs }}</h2>
            <button class="secondary-btn" type="button" @click="requesting = !requesting">
              {{ requesting ? d.cancel : d.requestMore }}
            </button>
          </div>
          <form v-if="requesting" class="form-grid developer-form" @submit.prevent="submitRequest">
            <fieldset class="developer-field-wide">
              <DeveloperApiPicker
                v-model="requestForm.apiCodes"
                :disabled="unavailableCodes"
                :docs="docs"
              />
            </fieldset>
            <label class="developer-field-wide">
              {{ d.requestReason }}
              <textarea v-model="requestForm.reason" maxlength="500" rows="3"></textarea>
            </label>
            <button class="primary-btn" type="submit">{{ d.submitRequest }}</button>
          </form>
        </section>
        <DeveloperTokens
          :app-id="app.id"
          :can-issue="canIssue"
          :max-days="profile.maxTokenDays"
          @changed="load"
          @failed="(message) => feedback.show(message, true)"
        />
        <DeveloperAppUsage
          :api-name="apiName"
          :app-id="app.id"
          @failed="(message) => feedback.show(message, true)"
        />
      </template>
    </DeveloperGate>
  </section>
</template>
