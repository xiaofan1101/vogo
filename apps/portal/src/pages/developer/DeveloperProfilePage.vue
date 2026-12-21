<script lang="ts" setup>
import { reactive, ref, watch } from 'vue';

import { saveDeveloperProfileApi } from '../../api';
import { copy, developerCopy as d } from '../../copy';
import { usePageMeta } from '../../site/page-meta';
import { errorText, useDeveloperProfile, useFeedback } from './developer';
import DeveloperGate from './DeveloperGate.vue';
import DeveloperNav from './DeveloperNav.vue';

defineOptions({ name: 'PortalDeveloperProfilePage' });

const { agreementCurrent, error, load, loading, profile, signedIn } = useDeveloperProfile();
const feedback = useFeedback();
const form = reactive({ contactName: '', displayName: '', website: '' });
const agreed = ref(false);
const saving = ref(false);

usePageMeta(() => ({ name: d.profile }));

watch(profile, (current) => {
  Object.assign(form, {
    contactName: current?.contactName ?? '',
    displayName: current?.displayName ?? '',
    website: current?.website ?? '',
  });
  agreed.value = agreementCurrent.value;
});

async function save() {
  const current = profile.value;
  if (!current) return;
  if (!agreed.value) {
    feedback.show(d.agreementRequired, true);
    return;
  }
  saving.value = true;
  try {
    await saveDeveloperProfileApi({
      ...form,
      agreed: true,
      agreementVersion: current.currentAgreementVersion,
    });
    feedback.show(copy.profileSaved);
    await load();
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
      <h1>{{ d.profile }}</h1>
      <p>{{ d.profileHint }}</p>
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
    <DeveloperGate :error="error" :loading="loading" :profile="profile" :signed-in="signedIn">
      <template v-if="profile">
        <p v-if="!profile.emailVerified" class="empty-state" role="alert">
          {{ d.emailUnverified }}
          <RouterLink to="/member">{{ copy.member }}</RouterLink>
        </p>
        <p v-else-if="profile.exists && !agreementCurrent" class="empty-state" role="alert">
          {{ d.agreementUpdated }}
        </p>
        <form class="form-grid" @submit.prevent="save">
          <label>
            {{ d.displayName }}
            <input v-model="form.displayName" maxlength="100" required />
          </label>
          <label>{{ d.contactName }}<input v-model="form.contactName" maxlength="100" /></label>
          <label>
            {{ d.website }}
            <input v-model="form.website" dir="ltr" maxlength="255" placeholder="https://" />
          </label>
          <label>
            {{ copy.email }}
            <input :value="profile.email" dir="ltr" readonly />
          </label>
          <label class="developer-consent">
            <input v-model="agreed" type="checkbox" />
            <span>
              {{ copy.legalConsent }}
              <RouterLink target="_blank" to="/legal/developer">
                {{ d.agreementLink }}
              </RouterLink>
            </span>
          </label>
          <button class="primary-btn" :disabled="saving || !profile.emailVerified" type="submit">
            {{ profile.exists ? copy.save : d.becomeDeveloper }}
          </button>
        </form>
      </template>
    </DeveloperGate>
  </section>
</template>
