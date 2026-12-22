<script lang="ts" setup>
import type { DeveloperToken, DeveloperTokenGrace } from '../../api';

import { computed, reactive, ref, watch } from 'vue';

import {
  createDeveloperTokenApi,
  deleteDeveloperTokenApi,
  getDeveloperTokensApi,
  rotateDeveloperTokenApi,
} from '../../api';
import { developerCopy as d, interpolate } from '../../copy';
import { formatLocalDateTime } from '../../time-text';
import { errorText, expiryDateRange, expiryFromDate } from './developer';

defineOptions({ name: 'PortalDeveloperTokens' });

/** canIssue：应用已启用且同意的是当前版本的开发者协议。 */
const props = defineProps<{ appId: string; canIssue: boolean; maxDays: number }>();
const emit = defineEmits<{ changed: []; failed: [message: string] }>();

const GRACES: DeveloperTokenGrace[] = ['none', '1h', '24h', '7d', '30d'];
const tokens = ref<DeveloperToken[]>([]);
const secret = ref('');
const copied = ref(false);
const saving = ref(false);
// rotating 为空时签发新 Token，否则轮换这一把。
const editing = ref(false);
const rotating = ref<DeveloperToken>();
// 吊销要点两次：第一次把按钮换成「确认吊销」。
const confirmingRevoke = ref('');
const form = reactive({ expiry: '', grace: '24h' as DeveloperTokenGrace, name: '', remark: '' });
const range = computed(() => expiryDateRange(new Date(), props.maxDays));

async function load() {
  try {
    const { items } = await getDeveloperTokensApi(props.appId);
    tokens.value = items;
  } catch (error) {
    emit('failed', errorText(error));
  }
}
watch(() => props.appId, load, { immediate: true });

function startIssue() {
  rotating.value = undefined;
  Object.assign(form, { expiry: '', grace: '24h', name: '', remark: '' });
  editing.value = true;
}
function startRotate(token: DeveloperToken) {
  rotating.value = token;
  Object.assign(form, { expiry: '', grace: '24h', name: token.name, remark: '' });
  editing.value = true;
}
async function submit() {
  if (!form.expiry) {
    emit('failed', d.expiryRequired);
    return;
  }
  saving.value = true;
  try {
    const expiresAt = expiryFromDate(form.expiry, new Date(), props.maxDays);
    const result = rotating.value
      ? await rotateDeveloperTokenApi({ expiresAt, grace: form.grace, id: rotating.value.id })
      : await createDeveloperTokenApi({
          appId: props.appId,
          expiresAt,
          name: form.name,
          remark: form.remark,
        });
    secret.value = result.token;
    copied.value = false;
    editing.value = false;
    await load();
    emit('changed');
  } catch (error) {
    emit('failed', errorText(error));
  } finally {
    saving.value = false;
  }
}
async function revoke(token: DeveloperToken) {
  if (confirmingRevoke.value !== token.id) {
    confirmingRevoke.value = token.id;
    return;
  }
  confirmingRevoke.value = '';
  try {
    await deleteDeveloperTokenApi(token.id);
    await load();
    emit('changed');
  } catch (error) {
    emit('failed', errorText(error));
  }
}
async function copySecret() {
  try {
    await navigator.clipboard.writeText(secret.value);
    copied.value = true;
  } catch {
    emit('failed', d.copyManually);
  }
}
</script>

<template>
  <section class="developer-section">
    <div class="developer-toolbar">
      <h2>{{ d.tokens }}</h2>
      <button class="primary-btn" :disabled="!canIssue" type="button" @click="startIssue">
        {{ d.newToken }}
      </button>
    </div>
    <p class="developer-muted">{{ interpolate(d.tokenRule, { days: maxDays }) }}</p>
    <div v-if="secret" class="developer-secret" role="alert">
      <p>{{ d.showOnce }}</p>
      <textarea dir="ltr" readonly rows="3" :value="secret"></textarea>
      <div class="developer-toolbar">
        <button class="secondary-btn" type="button" @click="copySecret">
          {{ copied ? d.copied : d.copy }}
        </button>
        <button class="primary-btn" type="button" @click="secret = ''">{{ d.stored }}</button>
      </div>
    </div>
    <form v-if="editing" class="form-grid developer-form" @submit.prevent="submit">
      <p v-if="rotating" class="developer-field-wide developer-muted">{{ d.rotateHelp }}</p>
      <label v-if="!rotating">
        {{ d.tokenName }}<input v-model="form.name" maxlength="100" required />
      </label>
      <label v-if="rotating">
        {{ d.grace }}
        <select v-model="form.grace">
          <option v-for="grace in GRACES" :key="grace" :value="grace">{{ d.graces[grace] }}</option>
        </select>
      </label>
      <label>
        {{ d.expiresAt }}
        <input v-model="form.expiry" :max="range.max" :min="range.min" required type="date" />
      </label>
      <label v-if="!rotating">{{ d.remark }}<input v-model="form.remark" maxlength="500" /></label>
      <div class="developer-toolbar developer-field-wide">
        <button class="secondary-btn" type="button" @click="editing = false">{{ d.cancel }}</button>
        <button class="primary-btn" :disabled="saving" type="submit">
          {{ rotating ? d.rotate : d.issue }}
        </button>
      </div>
    </form>
    <div class="data-table developer-tokens">
      <div class="table-row table-head">
        <span>{{ d.tokenName }}</span>
        <span>{{ d.tokenId }}</span>
        <span>{{ d.status }}</span>
        <span>{{ d.expiresAt }}</span>
        <span>{{ d.lastUsedAt }}</span>
        <span></span>
      </div>
      <div v-for="token in tokens" :key="token.id" class="table-row">
        <span>{{ token.name }}</span>
        <span dir="ltr"
          ><code>{{ token.tokenKey }}</code></span
        >
        <span>{{ d.tokenStates[token.state] }}</span>
        <span>{{ formatLocalDateTime(token.expiresAt) }}</span>
        <span>{{ formatLocalDateTime(token.lastUsedAt) || '—' }}</span>
        <span class="developer-actions">
          <button
            class="secondary-btn"
            :disabled="!canIssue"
            type="button"
            @click="startRotate(token)"
          >
            {{ d.rotate }}
          </button>
          <button class="secondary-btn" type="button" @click="revoke(token)">
            {{ confirmingRevoke === token.id ? d.revokeConfirm : d.revoke }}
          </button>
        </span>
      </div>
      <p v-if="tokens.length === 0">{{ d.tokensEmpty }}</p>
    </div>
  </section>
</template>
