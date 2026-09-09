<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { renderSafeMarkdown } from '../../../packages/utils/src/safe-markdown';
import {
  type ArticleItem,
  type BalanceLogItem,
  type BlockItem,
  changePasswordApi,
  checkinApi,
  type CheckinStatus,
  type DocumentCategoryItem,
  type DocumentItem,
  getArticleListApi,
  getBalanceLogsApi,
  getCheckinStatusApi,
  getDocumentDetailApi,
  getDocumentTreeApi,
  getHomeDataApi,
  getMemberMenusApi,
  getMemberNoticesApi,
  getPointsLogsApi,
  getProfileApi,
  type HomeData,
  loginApi,
  markMemberNoticesReadApi,
  type MemberMenuItem,
  type MemberNoticeItem,
  type MemberProfile,
  type PointsLogItem,
  registerApi,
  searchDocumentsApi,
  updateProfileApi,
} from './api';
import { copy, interpolate } from './copy';
import MemberAuthPanel from './MemberAuthPanel.vue';
defineOptions({ name: 'PortalApp' });
const memberHasLocalPassword = ref(false);
import { logoutApi } from './member-auth';

type MemberTab = 'balance' | 'checkin' | 'notices' | 'points' | 'profile' | 'security';

const loading = ref(false);
const authLoading = ref(false);
const memberLoading = ref(false);
const feedback = ref('');
const home = ref<HomeData>();
const articles = ref<ArticleItem[]>([]);
const member = ref<MemberProfile>();
const authMode = ref<'login' | 'register'>('login');
const memberTab = ref<MemberTab>('profile');
const checkin = ref<CheckinStatus>();
const pointsLogs = ref<PointsLogItem[]>([]);
const balanceLogs = ref<BalanceLogItem[]>([]);
const notices = ref<MemberNoticeItem[]>([]);
const memberMenus = ref<MemberMenuItem[]>([]);
const activeNotice = ref<MemberNoticeItem>();
const documentCategories = ref<DocumentCategoryItem[]>([]);
const documents = ref<DocumentItem[]>([]);
const selectedDocument = ref<DocumentItem>();
const documentCategoryId = ref('');
const documentKeyword = ref('');

const authForm = reactive({
  birthday: '',
  email: '',
  nickname: '',
  password: '',
  phone: '',
  realName: '',
  username: '',
});
const profileForm = reactive({
  birthday: '',
  email: '',
  gender: 0,
  nickname: '',
  phone: '',
  realName: '',
});
const passwordForm = reactive({ newPassword: '', oldPassword: '' });

const hero = computed(() => findBlock('hero'));
const pricing = computed(() => findBlock('pricing'));
const cases = computed(() => home.value?.blocks.filter((item) => item.code.includes('case')) ?? []);
const documentHtml = computed(() => renderSafeMarkdown(selectedDocument.value?.content || ''));
const noticeHtml = computed(() => renderSafeMarkdown(activeNotice.value?.content || ''));
const visibleDocuments = computed(() =>
  documentCategoryId.value
    ? documents.value.filter((item) => item.categoryId === documentCategoryId.value)
    : documents.value,
);

function findBlock(code: string): BlockItem | undefined {
  return home.value?.blocks.find((item) => item.code === code);
}

function setFeedback(value: string) {
  feedback.value = value;
  window.setTimeout(() => {
    if (feedback.value === value) feedback.value = '';
  }, 4000);
}

function syncProfileForm(profile: MemberProfile) {
  Object.assign(profileForm, {
    birthday: profile.birthday || '',
    email: profile.email || '',
    gender: profile.gender,
    nickname: profile.nickname || '',
    phone: profile.phone || '',
    realName: profile.realName || '',
  });
}

async function loadMemberData() {
  if (!localStorage.getItem('portalToken')) return;
  memberLoading.value = true;
  try {
    const [profile, checkinData, pointsData, balanceData, noticeData, menuData] = await Promise.all(
      [
        getProfileApi(),
        getCheckinStatusApi(),
        getPointsLogsApi(),
        getBalanceLogsApi(),
        getMemberNoticesApi(),
        getMemberMenusApi(),
      ],
    );
    member.value = profile;
    syncProfileForm(profile);
    checkin.value = checkinData;
    pointsLogs.value = pointsData.items;
    balanceLogs.value = balanceData.items;
    notices.value = noticeData.items;
    memberMenus.value = menuData.items;
  } catch {
    localStorage.removeItem('portalToken');
    member.value = undefined;
  } finally {
    memberLoading.value = false;
  }
}

async function loadDocuments() {
  const data = await getDocumentTreeApi();
  documentCategories.value = data.categories;
  documents.value = data.documents;
  if (!selectedDocument.value && data.documents[0]) await selectDocument(data.documents[0]);
}

async function loadData() {
  loading.value = true;
  try {
    const [homeData, articleData] = await Promise.all([getHomeDataApi(), getArticleListApi()]);
    home.value = homeData;
    if (homeData.page?.seoTitle) document.title = homeData.page.seoTitle;
    articles.value = articleData.items;
    await Promise.all([loadMemberData(), loadDocuments()]);
  } finally {
    loading.value = false;
  }
}

async function handleAuth() {
  authLoading.value = true;
  try {
    if (authMode.value === 'register') {
      await registerApi(authForm);
      authMode.value = 'login';
      setFeedback(copy.registerHint);
    } else {
      const result = await loginApi(authForm);
      localStorage.setItem('portalToken', result.accessToken);
      await loadMemberData();
    }
  } finally {
    authLoading.value = false;
  }
}

function clearMember() {
  localStorage.removeItem('portalToken');
  member.value = undefined;
  memberMenus.value = [];
}

async function logout() {
  try {
    await logoutApi();
  } finally {
    clearMember();
  }
}

async function saveProfile() {
  await updateProfileApi(profileForm);
  await loadMemberData();
  setFeedback(copy.profileSaved);
}

async function changePassword() {
  if (!passwordForm.oldPassword || !passwordForm.newPassword) return;
  await changePasswordApi(passwordForm);
  clearMember();
  setFeedback(copy.passwordChanged);
}

async function doCheckin() {
  checkin.value = await checkinApi();
  await loadMemberData();
}

async function showNotice(notice: MemberNoticeItem) {
  activeNotice.value = notice;
  if (!notice.isRead) {
    await markMemberNoticesReadApi([notice.id]);
    notice.isRead = true;
  }
}

async function selectDocument(document: DocumentItem) {
  selectedDocument.value = (await getDocumentDetailApi(document.slug)).item;
}

async function searchDocuments() {
  if (!documentKeyword.value.trim()) {
    await loadDocuments();
    return;
  }
  const data = await searchDocumentsApi(documentKeyword.value.trim());
  documentCategoryId.value = '';
  documents.value = data.items;
  selectedDocument.value = undefined;
  if (data.items[0]) await selectDocument(data.items[0]);
}

onMounted(loadData);
</script>

<template>
  <main :aria-busy="loading">
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark">V</span><span>{{ home?.site?.systemName || copy.homeTitle }}</span>
      </div>
      <nav>
        <a href="#product">{{ copy.product }}</a><a href="#solutions">{{ copy.solutions }}</a><a href="#pricing">{{ copy.pricing }}</a><a href="#content">{{ copy.content }}</a><a href="#docs">{{ copy.docs }}</a>
        <a
          v-for="item in memberMenus"
          :key="item.id"
          :href="item.path"
          :rel="item.external ? 'noopener noreferrer' : undefined"
          :target="item.external ? '_blank' : undefined"
          >{{ item.name }}</a>
        <a v-if="home?.site?.adminEntryEnabled" href="/admin/">{{ copy.admin }}</a>
      </nav>
      <a class="nav-action" href="#member">{{
        member?.nickname || member?.username || copy.login
      }}</a>
    </header>

    <div v-if="feedback" class="feedback" role="status">{{ feedback }}</div>

    <section class="hero">
      <div class="hero-copy">
        <p class="eyebrow">Tenant CMS + Member Portal</p>
        <h1>{{ hero?.title || copy.homeTitle }}</h1>
        <p>{{ hero?.subtitle || copy.homeSubtitle }}</p>
        <div class="hero-actions">
          <a class="primary-btn" href="#member">{{ copy.startNow }}</a><a class="secondary-btn" href="#content">{{ copy.viewContent }}</a>
        </div>
      </div>
      <div class="product-shot" aria-label="SaaS dashboard preview">
        <div class="shot-toolbar"><span></span><span></span><span></span></div>
        <div class="shot-grid">
          <div class="metric strong">Tenant</div>
          <div class="metric">Member</div>
          <div class="metric">CMS</div>
          <div class="chart"></div>
          <div class="list"></div>
        </div>
      </div>
    </section>

    <section id="product" class="section">
      <div>
        <p class="eyebrow">Product</p>
        <h2>{{ copy.features }}</h2>
        <p>{{ copy.featuresHint }}</p>
      </div>
      <div class="feature-grid">
        <article>
          <h3>{{ copy.featureCms }}</h3>
          <p>{{ copy.featureCmsHint }}</p>
        </article>
        <article>
          <h3>{{ copy.featureMember }}</h3>
          <p>{{ copy.featureMemberHint }}</p>
        </article>
        <article>
          <h3>{{ copy.featureOps }}</h3>
          <p>{{ copy.featureOpsHint }}</p>
        </article>
      </div>
    </section>
    <section id="solutions" class="section muted">
      <p class="eyebrow">Solutions</p>
      <h2>{{ copy.solutionsHint }}</h2>
      <div class="solution-grid">
        <article>Tenant Website</article>
        <article>Independent Portal</article>
        <article>Member Operations</article>
        <article>Content Operations</article>
      </div>
    </section>
    <section id="pricing" class="section pricing">
      <div>
        <p class="eyebrow">Pricing</p>
        <h2>{{ pricing?.title || copy.pricing }}</h2>
        <p>{{ pricing?.content || copy.pricingHint }}</p>
      </div>
      <div class="price-card">
        <span>{{ copy.pricingName }}</span><strong>{{ copy.pricingValue }}</strong>
        <p>CMS · Member · Portal · Operations</p>
      </div>
    </section>

    <section id="content" class="section">
      <p class="eyebrow">Content</p>
      <h2>{{ copy.latestContent }}</h2>
      <div class="article-grid">
        <article v-for="item in articles" :key="item.id">
          <span>{{ item.type }}</span>
          <h3>{{ item.title }}</h3>
          <p>{{ item.summary || item.content }}</p>
        </article>
        <article v-if="articles.length === 0">
          <span>CMS</span>
          <h3>{{ copy.noArticles }}</h3>
          <p>{{ copy.noArticlesHint }}</p>
        </article>
      </div>
    </section>
    <section v-if="cases.length > 0" class="section muted">
      <p class="eyebrow">Cases</p>
      <h2>{{ copy.cases }}</h2>
      <div class="article-grid">
        <article v-for="item in cases" :key="item.id">
          <h3>{{ item.title }}</h3>
          <p>{{ item.content }}</p>
        </article>
      </div>
    </section>

    <section id="docs" class="section docs-section">
      <div class="section-heading">
        <div>
          <p class="eyebrow">Documentation</p>
          <h2>{{ copy.docs }}</h2>
          <p>{{ copy.docsHint }}</p>
        </div>
        <div class="search-box">
          <input
            v-model="documentKeyword"
            :placeholder="copy.searchDocs"
            @keyup.enter="searchDocuments"
          /><button class="primary-btn" type="button" @click="searchDocuments">
            {{ copy.search }}
          </button>
        </div>
      </div>
      <div class="docs-layout">
        <aside class="docs-sidebar">
          <button
            :class="{ active: !documentCategoryId }"
            type="button"
            @click="documentCategoryId = ''"
          >
            {{ copy.allDocuments }}
</button><button
            v-for="category in documentCategories"
            :key="category.id"
            :class="{ active: documentCategoryId === category.id }"
            type="button"
            @click="documentCategoryId = category.id"
          >
            {{ category.name }}
          </button>
        </aside>
        <div class="docs-list">
          <button
            v-for="item in visibleDocuments"
            :key="item.id"
            :class="{ active: selectedDocument?.id === item.id }"
            type="button"
            @click="selectDocument(item)"
          >
            <strong>{{ item.title }}</strong><span>{{ item.summary }}</span>
          </button>
          <p v-if="visibleDocuments.length === 0">{{ copy.docsEmpty }}</p>
        </div>
        <article v-if="selectedDocument" class="markdown-body">
          <p class="eyebrow">{{ selectedDocument.categoryName }}</p>
          <h2>{{ selectedDocument.title }}</h2>
          <p class="document-summary">{{ selectedDocument.summary }}</p>
          <div v-html="documentHtml"></div>
        </article>
      </div>
    </section>

    <section id="member" class="section member-section muted">
      <div class="section-heading">
        <div>
          <p class="eyebrow">Member</p>
          <h2>{{ copy.member }}</h2>
          <p>{{ copy.authHint }}</p>
        </div>
      </div>
      <div v-if="member" class="member-center" :aria-busy="memberLoading">
        <aside class="member-sidebar">
          <div class="member-identity">
            <img v-if="member.avatarUrl" :src="member.avatarUrl" :alt="copy.member" />
            <div>
              <h3>{{ member.nickname || member.username }}</h3>
              <p>{{ copy.memberId }}: {{ member.userId }}</p>
            </div>
          </div>
          <div class="member-metrics">
            <span><small>{{ copy.points }}</small><strong>{{ member.points }}</strong></span><span><small>{{ copy.balance }}</small><strong>{{ member.balance }}</strong></span>
          </div>
          <button
            v-for="tab in [
              'profile',
              'checkin',
              'points',
              'balance',
              'notices',
              'security',
            ] as MemberTab[]"
            :key="tab"
            :class="{ active: memberTab === tab }"
            type="button"
            @click="memberTab = tab"
          >
            {{
              tab === 'profile'
                ? copy.profile
                : tab === 'checkin'
                  ? copy.checkin
                  : tab === 'points'
                    ? copy.pointsHistory
                    : tab === 'balance'
                      ? copy.balanceHistory
                      : tab === 'notices'
                        ? copy.notices
                        : copy.security
            }}
</button><button class="logout-button" type="button" @click="logout">{{ copy.logout }}</button>
        </aside>
        <div class="member-content">
          <form v-if="memberTab === 'profile'" class="form-grid" @submit.prevent="saveProfile">
            <label>{{ copy.nickname }}<input v-model="profileForm.nickname" /></label><label>{{ copy.realName }}<input v-model="profileForm.realName" /></label><label>{{ copy.phone }}<input v-model="profileForm.phone" /></label><label>{{ copy.email }}<input v-model="profileForm.email" type="email" /></label><label>{{ copy.birthday }}<input v-model="profileForm.birthday" type="date" /></label><label>{{ copy.gender
              }}<select v-model="profileForm.gender">
                <option :value="0">-</option>
                <option :value="1">Male</option>
                <option :value="2">Female</option>
              </select></label><button class="primary-btn" type="submit">{{ copy.save }}</button>
          </form>
          <div v-else-if="memberTab === 'checkin'" class="checkin-card">
            <h3>{{ checkin?.checkedIn ? copy.checkinDone : copy.checkin }}</h3>
            <p>{{ interpolate(copy.checkinReward, { points: checkin?.rewardPoints || 0 }) }}</p>
            <button
              class="primary-btn"
              :disabled="checkin?.checkedIn"
              type="button"
              @click="doCheckin"
            >
              {{ checkin?.checkedIn ? copy.checkinDone : copy.checkinNow }}
            </button>
          </div>
          <div v-else-if="memberTab === 'points'" class="data-table">
            <div class="table-row table-head">
              <span>{{ copy.content }}</span><span>{{ copy.points }}</span><span>{{ copy.pointsBalance }}</span><span>{{ copy.balanceAfter }}</span>
            </div>
            <div v-for="item in pointsLogs" :key="item.id" class="table-row">
              <span>{{ item.reason || item.changeType }}</span><span>{{ item.points }}</span><span>{{ item.balance }}</span><span>{{ item.createdAt }}</span>
            </div>
            <p v-if="pointsLogs.length === 0">{{ copy.noData }}</p>
          </div>
          <div v-else-if="memberTab === 'balance'" class="data-table">
            <div class="table-row table-head">
              <span>{{ copy.content }}</span><span>{{ copy.balanceBefore }}</span><span>{{ copy.balanceAfter }}</span><span>{{ copy.balance }}</span>
            </div>
            <div v-for="item in balanceLogs" :key="item.id" class="table-row">
              <span>{{ item.reason || item.changeType }}</span><span>{{ item.beforeBalance }}</span><span>{{ item.afterBalance }}</span><span>{{ item.amount }}</span>
            </div>
            <p v-if="balanceLogs.length === 0">{{ copy.noData }}</p>
          </div>
          <div v-else-if="memberTab === 'notices'" class="notice-layout">
            <div class="notice-list">
              <button
                v-for="item in notices"
                :key="item.id"
                :class="{ active: activeNotice?.id === item.id }"
                type="button"
                @click="showNotice(item)"
              >
                <strong>{{ item.title }}</strong><span>{{ item.isRead ? copy.read : copy.unread }}</span>
              </button>
              <p v-if="notices.length === 0">{{ copy.noData }}</p>
            </div>
            <article v-if="activeNotice" class="markdown-body">
              <h3>{{ activeNotice.title }}</h3>
              <button
                v-if="!activeNotice.isRead"
                class="secondary-btn"
                type="button"
                @click="showNotice(activeNotice)"
              >
                {{ copy.markRead }}
              </button>
              <div v-html="noticeHtml"></div>
            </article>
          </div>
          <form
            v-else-if="memberHasLocalPassword"
            class="security-form"
            @submit.prevent="changePassword"
          >
            <label>{{ copy.oldPassword
              }}<input v-model="passwordForm.oldPassword" type="password" /></label><label>{{ copy.newPassword
              }}<input v-model="passwordForm.newPassword" type="password" /></label><button class="primary-btn" type="submit">{{ copy.changePassword }}</button>
          </form>
        </div>
      </div>
      <div v-else class="auth-box">
        <div class="auth-tabs">
          <button
            :class="{ active: authMode === 'login' }"
            type="button"
            @click="authMode = 'login'"
          >
            {{ copy.login }}
</button><button
            :class="{ active: authMode === 'register' }"
            type="button"
            @click="authMode = 'register'"
          >
            {{ copy.register }}
          </button>
        </div>
        <input v-model="authForm.username" :placeholder="copy.username" /><input
          v-model="authForm.password"
          :placeholder="copy.password"
          type="password"
        /><template v-if="authMode === 'register'">
          <input v-model="authForm.nickname" :placeholder="copy.nickname" /><input
            v-model="authForm.realName"
            :placeholder="copy.realName"
          /><input v-model="authForm.phone" :placeholder="copy.phone" /><input
            v-model="authForm.email"
            :placeholder="copy.email"
            type="email"
          /><input v-model="authForm.birthday" type="date" />
</template><button class="primary-btn full" :disabled="authLoading" type="button" @click="handleAuth">
          {{ authLoading ? copy.process : authMode === 'login' ? copy.login : copy.register }}
        </button>
      </div>
      <MemberAuthPanel
        v-if="!member || memberTab === 'security'"
        :authenticated="!!member"
        @signed-in="loadMemberData"
        @credentials-changed="clearMember"
        @security-loaded="memberHasLocalPassword = $event"
      />
    </section>

    <footer>{{ home?.site?.name || 'Vogo' }} © 2026</footer>
  </main>
</template>
