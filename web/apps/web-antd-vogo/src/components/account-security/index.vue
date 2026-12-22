<script setup lang="ts">
import type { SecurityTarget } from './actions';

import type { SecurityCommand, SecuritySummary } from '#/api/account-security';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import { getSecurityApi, manageSecurityApi } from '#/api/account-security';
import { resetMemberMfaApi } from '#/api/member/member';
import { getMfaStatusApi, resetUserMfaApi } from '#/api/system/user-mfa';
import { $t, $te } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { MFA_CODE_PATTERN } from '#/utils/mfa';
import { STEP_UP_NOT_ENABLED_REASON } from '#/utils/response-error-code';
import { showStepUpNotice } from '#/utils/step-up-notice';

import { batchActions, securityLabel, securityPermissions, stepUpActions } from './actions';

const props = defineProps<{
  busy?: boolean;
  ids?: string[];
  member?: boolean;
  record?: SecurityTarget;
  selfId?: string;
}>();
const emit = defineEmits<{ success: [] }>();
const visible = defineModel<boolean>('open', { default: false });

// 锁定弹窗默认的截止时间：从现在起 30 分钟，与登录失败锁定的默认时长一致。
const DEFAULT_LOCK_MINUTES = 30;

const { hasAccessByCodes } = useAccess();
const datePickerPresets = computed(() => createDatePickerPresets());
const target = ref<SecurityTarget>();
const data = ref<SecuritySummary>();
const active = ref('overview');
const loading = ref(false);
const working = ref(false);
const command = ref<SecurityCommand>();
const needsCode = computed(() => stepUpActions.includes(command.value?.action ?? ''));
const invalidCode = computed(
  () => needsCode.value && !MFA_CODE_PATTERN.test(command.value?.operatorCode ?? ''),
);
const subject = ref('');
const blocked = computed(() => !props.member && target.value?.id === props.selfId);
const allowed = (action: string) =>
  securityPermissions(!!props.member, action).every((code) => hasAccessByCodes([code]));
const batch = computed(() =>
  batchActions.filter(
    (action) => allowed(action) && (props.member || !['cancel', 'require'].includes(action)),
  ),
);
const options = computed(() => {
  const s = data.value;
  if (!s) return [];
  const groups = [
    {
      title: $t('security.access'),
      items: [
        ...(props.member ? [[s.changeRequested ? 'cancel' : 'require', s.local]] : []),
        [s.lockedUntil ? 'unlock' : 'lock', true],
        ['clear-failures', true],
        ['validity', true],
        ['kick', true],
      ],
    },
    {
      title: $t('core.mfa.title'),
      items: [
        [s.mfaRequired ? 'cancel-mfa' : 'require-mfa', true],
        ['reset-mfa', s.mfaEnabled],
        ['rebind', s.mfaEnabled],
        ['renew-codes', s.mfaEnabled],
      ],
    },
    {
      title: $t('security.delivery'),
      items: [
        ['verify-email', s.canMail && s.mail && !s.mailVerified],
        ...(props.member ? [] : [['verify-phone', s.canSms && s.loginPhone && !s.phoneVerified]]),
        ['reset-email', s.canMail && s.mailVerified && s.local],
        ['reset-sms', s.canSms && s.phoneVerified && s.local],
        ['cancel-reset', s.local],
        ['invite', s.canInvite],
        ['cancel-invite', s.local],
        ['notify', s.active],
      ],
    },
    {
      title: $t('security.assist'),
      items: props.member
        ? [
            ['assist-email', s.active],
            ['assist-phone', s.active],
            ['assist-password', s.active && !s.local],
            ['assist-unbind', s.active && (!!s.bindings?.length || s.phoneVerified)],
          ]
        : [],
    },
  ];
  return groups
    .map((group) => ({
      title: group.title,
      items: group.items
        .map(([action, enabled]) => ({ action: String(action), enabled: !!enabled }))
        .filter((item) => allowed(item.action)),
    }))
    .filter((group) => group.items.length);
});
let generation = 0;
async function load(row: SecurityTarget) {
  const request = ++generation;
  loading.value = true;
  data.value = undefined;
  try {
    const summary = await getSecurityApi(!!props.member, row.id);
    if (request === generation) data.value = summary;
  } finally {
    if (request === generation) loading.value = false;
  }
}
watch(visible, async (value) => {
  if (!value || !props.record) return;
  target.value = props.record;
  active.value = 'overview';
  await load(props.record);
});
function accountLabel(row: SecurityTarget, current?: SecuritySummary) {
  if (!row.fromLoginLog) return row.username;
  const name = current?.username;
  const parts = [`#${row.id}`];
  if (name) parts.push(`${$t('security.center.currentAccount')} ${name}`);
  if (row.username && name !== row.username) {
    parts.push(`${$t('security.center.loginAccount')} ${row.username}`);
  }
  return parts.join(' · ');
}
async function confirm(action: string, row?: SecurityTarget, device?: string) {
  const ids = row ? [row.id] : [...(props.ids ?? [])];
  const s = row && visible.value && target.value?.id === row.id ? data.value : undefined;
  const label = row ? accountLabel(row, s) : $t('security.targets', { count: ids.length });
  if (working.value) return;
  // 这里直接展示输入框。先查本人状态，避免未绑定时必须先编一个码才能看到开启入口。
  if (stepUpActions.includes(action)) {
    working.value = true;
    try {
      const status = await getMfaStatusApi();
      if (!status.available) {
        message.error(
          action === 'rebind' ? $t('security.mfaNotSupported') : $t('core.mfa.unavailable'),
        );
        return;
      }
      if (!status.enabled)
        return showStepUpNotice(STEP_UP_NOT_ENABLED_REASON, $t('security.enableMfaFirst'));
    } catch {
      // 请求层已经提示，不能在状态未知时打开确认框。
      return;
    } finally {
      working.value = false;
    }
  }
  subject.value = label;
  command.value = {
    action,
    ids,
    operatorCode: '',
    device,
    from: action === 'validity' ? s?.validFrom || null : undefined,
    until: initialUntil(action, s),
  };
}
function initialUntil(action: string, s?: SecuritySummary) {
  if (action === 'lock') {
    return interfaceNow().add(DEFAULT_LOCK_MINUTES, 'minute').format('YYYY-MM-DDTHH:mm:ssZ');
  }
  return action === 'validity' ? s?.validUntil || null : undefined;
}
function close() {
  if (!working.value) command.value = undefined;
}
async function submit() {
  const cmd = command.value;
  if (!cmd || working.value || invalidCode.value) return;
  if (
    cmd.action === 'lock' &&
    (!cmd.until || !parseInterfaceTime(cmd.until).isAfter(interfaceNow()))
  )
    return message.warning($t('system.texts.lockUntilMustBeFuture'));
  working.value = true;
  try {
    // 重置二次验证沿用两端原有的接口，其余操作走账号安全接口。
    const [id] = cmd.ids;
    const resetMfa = props.member ? resetMemberMfaApi : resetUserMfaApi;
    await (cmd.action === 'reset-mfa' && id
      ? resetMfa(id, cmd.operatorCode)
      : manageSecurityApi(!!props.member, { ...cmd }));
    command.value = undefined;
    message.success($t('system.texts.operationSuccessful'));
    emit('success');
    if (visible.value && target.value) await load(target.value);
  } catch {
    // 请求层已显示服务端提示。保留目标和操作供重试，不能保留操作人动态码。
    if (visible.value && target.value && cmd.action === 'invite') await load(target.value);
  } finally {
    cmd.operatorCode = '';
    working.value = false;
  }
}
const warning = computed(() => {
  const a = command.value?.action ?? '';
  if (a === 'reset-mfa' || a === 'rebind')
    return $t('system.texts.resetMfaConfirm', { arg0: subject.value });
  if (a === 'require' || a === 'cancel') return $t(`system.user.passwordChange.${a}Hint`);
  if (a === 'renew-codes') return $t('security.codesHint');
  if (a === 'validity') return $t('security.validityHint');
  if (a === 'kick' || a === 'lock') return $t('security.kickHint');
  if (a.startsWith('assist-')) return $t('security.assistHint');
  if (['invite', 'reset-email', 'reset-sms', 'verify-email', 'verify-phone'].includes(a))
    return $t('security.sendHint');
  return '';
});
const date = (s?: string) => (s ? formatDateTime(s) : '—');
// 接口返回编码，按语言显示；没有对应文案的新编码原样显示。
const codeText = (key: string, raw: string) => (raw && $te(key) ? $t(key) : raw);
defineExpose({ confirm });
</script>
<template>
  <a-dropdown
    v-if="ids && batch.length"
    :trigger="['click']"
    :disabled="busy || !ids.length || ids.length > 100"
  >
    <a-button :disabled="busy || !ids.length || ids.length > 100"
      >{{ $t('security.batch') }} <IconifyIcon icon="lucide:chevron-down"
    /></a-button>
    <template #overlay>
      <a-menu
        ><a-menu-item v-for="a in batch" :key="a" @click="confirm(a)">{{
          securityLabel(a)
        }}</a-menu-item></a-menu
      >
    </template>
  </a-dropdown>
  <a-drawer
    v-model:open="visible"
    :title="
      target ? [$t('security.title'), accountLabel(target, data)].join(' · ') : $t('security.title')
    "
    width="min(680px, 100vw)"
  >
    <a-spin :spinning="loading">
      <a-tabs v-if="data" v-model:active-key="active">
        <a-tab-pane key="overview" :tab="$t('security.overview')">
          <a-descriptions size="small" :column="1" bordered>
            <a-descriptions-item :label="$t('core.login.password')">
              {{ data.local ? date(data.passwordChangedAt) : '—' }}
              <a-tag
                v-if="data.changeRequested || data.mustChange || data.passwordExpired"
                color="orange"
                >{{ securityLabel('require') }}</a-tag
              >
            </a-descriptions-item>
            <a-descriptions-item :label="$t('security.validity')"
              >{{ date(data.validFrom) }} ~ {{ date(data.validUntil) }}</a-descriptions-item
            >
            <a-descriptions-item :label="$t('system.texts.lockUntil')">{{
              date(data.lockedUntil)
            }}</a-descriptions-item>
            <a-descriptions-item :label="$t('core.mfa.title')">
              {{ $t(data.mfaEnabled ? 'core.mfa.statusEnabled' : 'core.mfa.statusDisabled') }}
              <a-tag v-if="data.mfaRequired || data.tenantMfaRequired" color="blue">{{
                $t('security.require-mfa')
              }}</a-tag>
              <div v-if="data.mfaEnabled">
                {{ date(data.mfaSince) }} · {{ $t('core.mfa.recoveryRemaining') }}
                {{ data.recoveryCount }}
              </div>
            </a-descriptions-item>
            <a-descriptions-item
              v-for="item in [
                { label: $t('member.list.email'), value: data.mail, verified: data.mailVerified },
                {
                  label: $t(member ? 'security.loginPhone' : 'member.list.phone'),
                  value: data.loginPhone,
                  verified: data.phoneVerified,
                },
              ]"
              :key="item.label"
              :label="item.label"
            >
              {{ item.value || '—' }}
              <a-tag v-if="item.value" :color="item.verified ? 'green' : 'default'">{{
                $t(item.verified ? 'member.list.emailVerified' : 'member.list.emailUnverified')
              }}</a-tag>
            </a-descriptions-item>
            <a-descriptions-item v-if="member" :label="$t('security.bindings')">
              <div v-for="b in data.bindings" :key="b.provider + b.boundAt">
                {{ codeText(`member-auth.${b.provider}`, b.provider) }} ·
                {{ codeText(`security.binding-${b.status}`, b.status) }} · {{ date(b.boundAt) }}
              </div>
              <span v-if="!data.bindings?.length">—</span>
            </a-descriptions-item>
          </a-descriptions>
          <section v-for="group in options" :key="group.title" class="mt-5">
            <h3 class="mb-2 font-semibold">{{ group.title }}</h3>
            <a-space wrap>
              <a-button
                v-for="item in group.items"
                :key="item.action"
                :disabled="blocked || !item.enabled"
                :title="blocked || !item.enabled ? $t('security.unavailable') : undefined"
                @click="confirm(item.action, target)"
                >{{ securityLabel(item.action) }}</a-button
              >
            </a-space>
          </section>
        </a-tab-pane>
        <a-tab-pane key="devices" :tab="$t('security.devices')">
          <a-empty v-if="!data.devices?.length" />
          <div
            v-for="device in data.devices"
            :key="device.key"
            class="mb-4 flex items-center justify-between gap-3 border-b pb-4"
          >
            <div class="min-w-0 break-words">
              <strong>{{ device.ip || '—' }}</strong> · {{ date(device.loginTime) }}
              {{ codeText(`security.method-${device.method}`, device.method) }}
              <div class="text-muted-foreground text-sm">{{ device.agent }}</div>
            </div>
            <a-button
              v-if="allowed('device')"
              :disabled="blocked"
              @click="confirm('device', target, device.key)"
              >{{ $t('security.device') }}</a-button
            >
          </div>
        </a-tab-pane>
        <a-tab-pane key="events" :tab="$t('security.events')">
          <a-empty v-if="!data.events?.length" />
          <div v-for="(e, i) in data.events" :key="i" class="mb-3 border-b pb-3">
            <a-tag :color="e.result === 'success' ? 'green' : 'red'">{{
              [
                securityLabel(e.action),
                $t(
                  e.result === 'success'
                    ? 'system.texts.operationSuccessful'
                    : 'system.texts.failed',
                ),
              ].join(' · ')
            }}</a-tag
            >{{ e.destination }}
            <div class="text-muted-foreground mt-1 text-sm">
              {{ date(e.createdAt) }} · {{ $t('security.actor') }} {{ e.actor }}
            </div>
          </div>
        </a-tab-pane>
      </a-tabs>
    </a-spin>
  </a-drawer>
  <a-modal
    v-if="command"
    open
    centered
    :title="securityLabel(command.action)"
    :confirm-loading="working"
    :ok-button-props="{ disabled: invalidCode }"
    :mask-closable="false"
    @cancel="close"
    @ok="submit"
  >
    <div class="mb-3 font-semibold">{{ subject }}</div>
    <a-alert v-if="warning" class="mb-4" type="warning" show-icon :message="warning" />
    <a-form layout="vertical">
      <a-form-item v-if="command.action === 'validity'" :label="$t('security.from')"
        ><a-date-picker
          v-model:value="command.from"
          :presets="datePickerPresets"
          class="w-full"
          show-time
          value-format="YYYY-MM-DDTHH:mm:ssZ"
      /></a-form-item>
      <a-form-item
        v-if="['lock', 'validity'].includes(command.action)"
        :label="$t(command.action === 'lock' ? 'system.texts.lockUntil' : 'security.until')"
        ><a-date-picker
          v-model:value="command.until"
          :presets="datePickerPresets"
          class="w-full"
          show-time
          value-format="YYYY-MM-DDTHH:mm:ssZ"
      /></a-form-item>
      <a-form-item v-if="needsCode" required :label="$t('security.operator')"
        ><a-input
          v-model:value="command.operatorCode"
          autocomplete="one-time-code"
          inputmode="numeric"
          :placeholder="$t('core.mfa.codePlaceholder')"
          :maxlength="6"
          @press-enter="submit"
      /></a-form-item>
    </a-form>
  </a-modal>
</template>
