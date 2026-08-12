<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import {
  type ArticleItem,
  type BlockItem,
  getArticleListApi,
  getHomeDataApi,
  getProfileApi,
  type HomeData,
  loginApi,
  type LoginResult,
  type MemberProfile,
  registerApi,
} from './api';

const loading = ref(false);
const authLoading = ref(false);
const home = ref<HomeData>();
const articles = ref<ArticleItem[]>([]);
const member = ref<LoginResult | MemberProfile>();
const authMode = ref<'login' | 'register'>('login');
const authForm = reactive({
  birthday: '',
  email: '',
  nickname: '',
  password: '',
  phone: '',
  realName: '',
  username: '',
});

const hero = computed(() => findBlock('hero'));
const features = computed(() => findBlock('features'));
const pricing = computed(() => findBlock('pricing'));
const cases = computed(() => home.value?.blocks.filter((item) => item.code.includes('case')) ?? []);
const memberAvatarUrl = computed(() => {
  const current = member.value;
  return current && 'avatarUrl' in current ? current.avatarUrl : '';
});

function findBlock(code: string): BlockItem | undefined {
  return home.value?.blocks.find((item) => item.code === code);
}

async function loadData() {
  loading.value = true;
  try {
    const [homeData, articleData] = await Promise.all([getHomeDataApi(), getArticleListApi()]);
    home.value = homeData;
    articles.value = articleData.items;
    await loadProfile();
  } finally {
    loading.value = false;
  }
}

async function loadProfile() {
  if (!localStorage.getItem('portalToken')) return;
  try {
    member.value = await getProfileApi();
  } catch {
    localStorage.removeItem('portalToken');
    member.value = undefined;
  }
}

async function handleAuth() {
  authLoading.value = true;
  try {
    if (authMode.value === 'register') {
      await registerApi(authForm);
      authMode.value = 'login';
    } else {
      const result = await loginApi(authForm);
      localStorage.setItem('portalToken', result.accessToken);
      member.value = result;
      await loadProfile();
    }
  } finally {
    authLoading.value = false;
  }
}

function logout() {
  localStorage.removeItem('portalToken');
  member.value = undefined;
}

onMounted(loadData);
</script>

<template>
  <main>
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark">V</span>
        <span>{{ home?.site?.systemName || 'Vogo SaaS' }}</span>
      </div>
      <nav>
        <a href="#product">产品</a>
        <a href="#solutions">方案</a>
        <a href="#pricing">价格</a>
        <a href="#content">内容</a>
        <a v-if="home?.site?.adminEntryEnabled" href="/admin/">后台</a>
      </nav>
      <a class="nav-action" href="#member">{{ member?.nickname || member?.username || '登录' }}</a>
    </header>

    <section class="hero">
      <div class="hero-copy">
        <p class="eyebrow">Tenant CMS + Member Portal</p>
        <h1>{{ hero?.title || 'Vogo SaaS 管理平台' }}</h1>
        <p>{{ hero?.subtitle || '统一租户、官网内容、会员和运维能力。' }}</p>
        <div class="hero-actions">
          <a class="primary-btn" href="#member">立即试用</a>
          <a class="secondary-btn" href="#content">查看内容</a>
        </div>
      </div>
      <div class="product-shot" aria-label="SaaS dashboard preview">
        <div class="shot-toolbar">
          <span></span>
          <span></span>
          <span></span>
        </div>
        <div class="shot-grid">
          <div class="metric strong">租户</div>
          <div class="metric">会员</div>
          <div class="metric">CMS</div>
          <div class="chart"></div>
          <div class="list"></div>
        </div>
      </div>
    </section>

    <section id="product" class="section">
      <div>
        <p class="eyebrow">Product</p>
        <h2>{{ features?.title || '核心能力' }}</h2>
        <p>{{ features?.content || '租户、权限、支付、CMS、会员、运维一体化。' }}</p>
      </div>
      <div class="feature-grid">
        <article>
          <h3>租户化官网</h3>
          <p>平台和普通租户都能维护自己的官网首页、文章、案例和公告。</p>
        </article>
        <article>
          <h3>统一会员</h3>
          <p>所有前台会员按 tenant_id 隔离，和后台操作员账号分离。</p>
        </article>
        <article>
          <h3>运维闭环</h3>
          <p>健康检查、任务日志、迁移状态和存储状态集中查看。</p>
        </article>
      </div>
    </section>

    <section id="solutions" class="section muted">
      <p class="eyebrow">Solutions</p>
      <h2>适合多租户交付的后台系统</h2>
      <div class="solution-grid">
        <article>平台招商官网</article>
        <article>租户独立官网</article>
        <article>会员运营系统</article>
        <article>内容运营后台</article>
      </div>
    </section>

    <section id="pricing" class="section pricing">
      <div>
        <p class="eyebrow">Pricing</p>
        <h2>{{ pricing?.title || '灵活套餐' }}</h2>
        <p>{{ pricing?.content || '按应用能力和资源配额授权给租户。' }}</p>
      </div>
      <div class="price-card">
        <span>标准版</span>
        <strong>按租户授权</strong>
        <p>CMS、会员、官网、基础运维</p>
      </div>
    </section>

    <section id="content" class="section">
      <p class="eyebrow">Content</p>
      <h2>最新内容</h2>
      <div class="article-grid">
        <article v-for="item in articles" :key="item.id">
          <span>{{ item.type }}</span>
          <h3>{{ item.title }}</h3>
          <p>{{ item.summary || item.content }}</p>
        </article>
        <article v-if="articles.length === 0">
          <span>CMS</span>
          <h3>暂无已发布文章</h3>
          <p>在后台内容管理发布文章后，官网会自动展示。</p>
        </article>
      </div>
    </section>

    <section v-if="cases.length > 0" class="section muted">
      <p class="eyebrow">Cases</p>
      <h2>客户案例</h2>
      <div class="article-grid">
        <article v-for="item in cases" :key="item.id">
          <h3>{{ item.title }}</h3>
          <p>{{ item.content }}</p>
        </article>
      </div>
    </section>

    <section id="member" class="section member-panel">
      <div>
        <p class="eyebrow">Member</p>
        <h2>会员中心</h2>
        <p>会员账号属于当前租户，可用于官网登录和后续业务互动。</p>
      </div>
      <div class="auth-box">
        <template v-if="member">
          <div class="member-identity">
            <img v-if="memberAvatarUrl" :src="memberAvatarUrl" alt="会员头像" />
            <div>
              <h3>{{ member.nickname || member.username }}</h3>
              <p>用户ID：{{ member.userId }}</p>
            </div>
          </div>
          <p>当前租户：{{ member.tenantId || '-' }}</p>
          <button class="secondary-btn" type="button" @click="logout">退出登录</button>
        </template>
        <template v-else>
          <div class="auth-tabs">
            <button
              :class="{ active: authMode === 'login' }"
              type="button"
              @click="authMode = 'login'"
            >
              登录
            </button>
            <button
              :class="{ active: authMode === 'register' }"
              type="button"
              @click="authMode = 'register'"
            >
              注册
            </button>
          </div>
          <input v-model="authForm.username" placeholder="账号" />
          <input v-model="authForm.password" placeholder="密码" type="password" />
          <input v-if="authMode === 'register'" v-model="authForm.nickname" placeholder="昵称" />
          <input
            v-if="authMode === 'register'"
            v-model="authForm.realName"
            placeholder="真实姓名"
          />
          <input v-if="authMode === 'register'" v-model="authForm.phone" placeholder="手机号" />
          <input
            v-if="authMode === 'register'"
            v-model="authForm.email"
            placeholder="邮箱"
            type="email"
          />
          <input v-if="authMode === 'register'" v-model="authForm.birthday" type="date" />
          <button
            class="primary-btn full"
            :disabled="authLoading"
            type="button"
            @click="handleAuth"
          >
            {{ authLoading ? '处理中' : authMode === 'login' ? '登录' : '注册' }}
          </button>
        </template>
      </div>
    </section>

    <footer>{{ home?.site?.name || 'Vogo' }} © 2026</footer>
  </main>
</template>
