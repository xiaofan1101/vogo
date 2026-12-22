<script setup lang="ts">
import type { BotGroup, BotToolTarget } from '#/api/bot';

import { computed, onBeforeUnmount, ref } from 'vue';

import { message } from 'ant-design-vue';

import {
  cancelBotBindApi,
  createBotGroupApi,
  getBotBindStatusApi,
  getBotGroupsApi,
  startBotBindApi,
} from '#/api/bot';
import UserSelect from '#/components/user-select.vue';
import { $t } from '#/locales';

defineOptions({ name: 'BotGroupPicker' });

const props = defineProps<{ target: BotToolTarget }>();
const groups = defineModel<BotGroup[]>('groups', { required: true });

/** 与后端一致：每条配置最多 20 个群。 */
const MAX_GROUPS = 20;
const BIND_POLL_MS = 2000;

const platform = computed(() => props.target.config.platform);
const loading = ref(false);
const full = computed(() => groups.value.length >= MAX_GROUPS);

function add(group: BotGroup) {
  if (groups.value.some((item) => item.id === group.id)) return;
  if (full.value) {
    message.warning($t('bot.groupsTooMany'));
    return;
  }
  groups.value = [...groups.value, group];
}
function remove(id: string) {
  groups.value = groups.value.filter((item) => item.id !== id);
}

// 飞书、Lark：列出机器人所在的群来选。
const available = ref<BotGroup[]>([]);
const listed = ref(false);
async function list() {
  loading.value = true;
  try {
    const data = await getBotGroupsApi(props.target);
    available.value = data.items ?? [];
    listed.value = true;
  } finally {
    loading.value = false;
  }
}
const options = computed(() =>
  [...groups.value, ...available.value]
    .filter((item, index, all) => all.findIndex((other) => other.id === item.id) === index)
    .map((item) => ({ label: item.name || item.id, value: item.id })),
);
function select(ids: string[]) {
  const known = [...available.value, ...groups.value];
  groups.value = ids
    .slice(0, MAX_GROUPS)
    .map((id) => known.find((item) => item.id === id) ?? { id, name: '' });
}

// 钉钉、Telegram：手工填群编号。
const manual = ref<BotGroup>({ id: '', name: '' });
function addManual() {
  const group = { id: manual.value.id.trim(), name: manual.value.name.trim() };
  if (!group.id) {
    message.warning($t('bot.groupIdRequired'));
    return;
  }
  add(group);
  manual.value = { id: '', name: '' };
}

// 企业微信：由应用建一个新群。
const createOpen = ref(false);
const members = ref<string[]>([]);
const groupName = ref('');
async function create() {
  if (!groupName.value.trim() || members.value.length < 2) {
    message.warning($t('bot.createGroupRequired'));
    return;
  }
  loading.value = true;
  try {
    const data = await createBotGroupApi({
      ...props.target,
      name: groupName.value.trim(),
      userIds: members.value,
    });
    add(data.group);
    if (data.skipped > 0) message.warning($t('bot.groupSkipped', { count: data.skipped }));
    createOpen.value = false;
    members.value = [];
    groupName.value = '';
  } finally {
    loading.value = false;
  }
}

// 钉钉：在群里 @机器人 发 6 位数字，确认群名后加入。
const binding = ref<{ code: string; id: string }>();
const found = ref<{ group: BotGroup; sender: string }>();
const bindError = ref('');
let timer: ReturnType<typeof setTimeout> | undefined;
async function startBind() {
  loading.value = true;
  bindError.value = '';
  found.value = undefined;
  try {
    const data = await startBotBindApi(props.target);
    binding.value = { code: data.code, id: data.id };
    poll(data.id);
  } finally {
    loading.value = false;
  }
}
function poll(id: string) {
  clearTimeout(timer);
  timer = setTimeout(async () => {
    try {
      const data = await getBotBindStatusApi(id);
      if (binding.value?.id !== id) return;
      if (data.status === 'found') {
        found.value = { group: data.group, sender: data.sender };
        return;
      }
      if (data.status === 'failed' || data.status === 'expired') {
        bindError.value = data.reason || $t('bot.bindExpired');
        binding.value = undefined;
        return;
      }
    } catch {
      // 一次查询失败不影响绑定，下一次再查；过期由后端状态决定。
    }
    if (binding.value?.id === id) poll(id);
  }, BIND_POLL_MS);
}
function stopBind() {
  clearTimeout(timer);
  const id = binding.value?.id;
  binding.value = undefined;
  found.value = undefined;
  // 关掉页面时尽力断开；没送到也会在 5 分钟后自动断开。
  if (id) cancelBotBindApi(id).catch(() => undefined);
}
function confirmBind() {
  if (found.value) add(found.value.group);
  stopBind();
}
onBeforeUnmount(stopBind);
</script>

<template>
  <div>
    <template v-if="platform === 'feishu' || platform === 'lark'">
      <a-space-compact block>
        <a-select
          :value="groups.map((item) => item.id)"
          mode="multiple"
          option-filter-prop="label"
          :options="options"
          :placeholder="$t('bot.selectGroups')"
          class="min-w-0 flex-1"
          @change="(value: unknown) => select(value as string[])"
        />
        <a-button :loading="loading" @click="list">{{ $t('bot.loadGroups') }}</a-button>
      </a-space-compact>
      <div v-if="listed && available.length === 0" class="mt-1 text-sm text-muted-foreground">
        {{ $t('bot.noGroups') }}
      </div>
    </template>
    <template v-else>
      <ul v-if="groups.length > 0" class="mb-3 space-y-2 ps-0">
        <li v-for="item in groups" :key="item.id" class="flex min-w-0 items-center gap-2">
          <span class="min-w-0 flex-1 truncate" :title="item.id">{{ item.name || item.id }}</span>
          <a-button danger size="small" type="link" @click="remove(item.id)">
            {{ $t('common.delete') }}
          </a-button>
        </li>
      </ul>
      <a-space v-if="platform === 'wecom'" direction="vertical" class="w-full">
        <div class="text-sm text-muted-foreground">{{ $t('bot.wecomGroupHint') }}</div>
        <a-button v-if="!createOpen" :disabled="full" @click="createOpen = true">
          {{ $t('bot.createGroup') }}
        </a-button>
        <template v-else>
          <a-input v-model:value="groupName" :maxlength="50" :placeholder="$t('bot.groupName')" />
          <UserSelect
            v-model:value="members"
            mode="multiple"
            :placeholder="$t('bot.groupMembers')"
          />
          <a-space>
            <a-button type="primary" :loading="loading" @click="create">
              {{ $t('bot.createGroup') }}
            </a-button>
            <a-button @click="createOpen = false">{{ $t('common.cancel') }}</a-button>
          </a-space>
        </template>
      </a-space>
      <template v-else>
        <div v-if="platform === 'dingtalk'" class="mb-3">
          <a-button v-if="!binding" :disabled="full" :loading="loading" @click="startBind">
            {{ $t('bot.bindGroup') }}
          </a-button>
          <div v-else class="rounded border p-3" data-test="bot-bind">
            <template v-if="found">
              <p class="mb-2">
                {{ $t('bot.bindFound', { name: found.group.name, sender: found.sender }) }}
              </p>
              <a-space>
                <a-button type="primary" @click="confirmBind">{{ $t('bot.bindConfirm') }}</a-button>
                <a-button @click="stopBind">{{ $t('common.cancel') }}</a-button>
              </a-space>
            </template>
            <template v-else>
              <p class="mb-2">{{ $t('bot.bindHint') }}</p>
              <p class="mb-2 text-2xl font-semibold tracking-widest" dir="ltr">
                {{ binding.code }}
              </p>
              <a-button @click="stopBind">{{ $t('common.cancel') }}</a-button>
            </template>
          </div>
          <a-alert v-if="bindError" class="mt-2" type="error" show-icon :message="bindError" />
        </div>
        <a-space-compact block>
          <a-input
            v-model:value="manual.name"
            :maxlength="100"
            :placeholder="$t('bot.groupName')"
          />
          <a-input
            v-model:value="manual.id"
            :maxlength="512"
            :placeholder="platform === 'telegram' ? 'Chat ID' : $t('bot.groupId')"
          />
          <a-button :disabled="full" @click="addManual">{{ $t('bot.addGroup') }}</a-button>
        </a-space-compact>
      </template>
    </template>
  </div>
</template>
