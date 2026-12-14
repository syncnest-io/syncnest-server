<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  AlertCircle,
  ArrowDownToLine,
  CheckCircle2,
  ChevronDown,
  Info,
  LoaderCircle,
  RefreshCw,
  RotateCcw,
  Save,
  UserRoundCog,
} from '@lucide/vue'
import { ConnectError } from '@connectrpc/connect'
import PolicyFields from '../components/policies/PolicyFields.vue'
import { policyApi } from '../api/policy'
import { usersApi } from '../api/users'
import type { UserSummary } from '../gen/admin/v1/admin_pb'
import {
  INITIAL_POLICY_DRAFT,
  draftToInput,
  policyToDraft,
  validatePolicyDraft,
  type PolicyDraft,
} from '../utils/policy'

const loading = ref(true)
const loadError = ref('')

const defaultDraft = ref<PolicyDraft | null>(null)
const defaultBusy = ref(false)
const defaultError = ref('')
const defaultMessage = ref('')

const users = ref<UserSummary[]>([])
const selectedUserId = ref('')
const userDraft = ref<PolicyDraft | null>(null)
const userLoading = ref(false)
const userBusy = ref(false)
const userError = ref('')
const userMessage = ref('')

let userRequest = 0

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof ConnectError) return error.message || fallback
  return fallback
}

function displayUser(summary: UserSummary): string {
  const user = summary.user
  if (!user) return '未知用户'
  return `${user.displayName || user.username} · @${user.username}`
}

function capacity(value: string): string {
  return Number(value) > 0 ? `${value} GiB` : '不限'
}

function quantity(value: string, unit: string): string {
  return Number(value) > 0 ? `${value} ${unit}` : '不限'
}

const defaultSummary = computed(() => {
  const draft = defaultDraft.value
  if (!draft) return null
  return {
    quota: capacity(draft.quotaGiB),
    maxFileSize: `${draft.maxFileSizeGiB} GiB`,
    concurrent: quantity(draft.maxConcurrentUploads, '个'),
    dailyBytes: capacity(draft.dailyUploadGiB),
    dailyCount: quantity(draft.dailyUploadCount, '次'),
  }
})

async function loadUserPolicy() {
  const userId = selectedUserId.value
  if (!userId) {
    userDraft.value = null
    return
  }
  const requestId = ++userRequest
  userLoading.value = true
  userError.value = ''
  userMessage.value = ''
  try {
    const policy = await policyApi.getUser(userId)
    if (requestId !== userRequest) return
    userDraft.value = policyToDraft(policy)
  } catch (error) {
    if (requestId !== userRequest) return
    userDraft.value = null
    userError.value = errorMessage(error, '用户策略加载失败')
  } finally {
    if (requestId === userRequest) userLoading.value = false
  }
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const [policy, userList] = await Promise.all([policyApi.getDefault(), usersApi.list()])
    defaultDraft.value = policyToDraft(policy)
    users.value = userList
    const current = userList.find((item) => item.user?.id === selectedUserId.value)
    if (!current) selectedUserId.value = userList[0]?.user?.id ?? ''
    if (selectedUserId.value) {
      await loadUserPolicy()
    } else {
      userDraft.value = null
    }
  } catch (error) {
    loadError.value = errorMessage(error, '策略加载失败')
  } finally {
    loading.value = false
  }
}

async function saveDefault() {
  const draft = defaultDraft.value
  if (!draft) return
  defaultError.value = ''
  defaultMessage.value = ''
  const invalid = validatePolicyDraft(draft)
  if (invalid) {
    defaultError.value = invalid
    return
  }
  defaultBusy.value = true
  try {
    const policy = await policyApi.updateDefault(draftToInput(draft))
    defaultDraft.value = policyToDraft(policy)
    defaultMessage.value = '默认策略已保存，新上传将按新限制执行'
  } catch (error) {
    defaultError.value = errorMessage(error, '默认策略保存失败')
  } finally {
    defaultBusy.value = false
  }
}

function resetDefaultDraft() {
  defaultError.value = ''
  defaultMessage.value = ''
  defaultDraft.value = { ...INITIAL_POLICY_DRAFT }
}

async function saveUserPolicy() {
  const draft = userDraft.value
  if (!draft || !selectedUserId.value) return
  userError.value = ''
  userMessage.value = ''
  const invalid = validatePolicyDraft(draft)
  if (invalid) {
    userError.value = invalid
    return
  }
  userBusy.value = true
  try {
    const policy = await policyApi.updateUser(selectedUserId.value, draftToInput(draft))
    userDraft.value = policyToDraft(policy)
    userMessage.value = '该用户的单独策略已保存'
  } catch (error) {
    userError.value = errorMessage(error, '用户策略保存失败')
  } finally {
    userBusy.value = false
  }
}

function fillFromDefault() {
  if (!defaultDraft.value) return
  userError.value = ''
  userMessage.value = ''
  userDraft.value = { ...defaultDraft.value }
  userMessage.value = '已填入当前默认值，点击“保存用户策略”后生效'
}

onMounted(load)
</script>

<template>
  <main id="policy" class="workspace policy-workspace">
    <header class="topbar">
      <div><span class="eyebrow">账户与权限</span><h1>策略设置</h1><p>配置用户的上传与存储限制，未单独配置的用户继承系统默认策略</p></div>
      <div class="topbar-actions">
        <button class="secondary-button" type="button" :disabled="loading" @click="load"><RefreshCw :class="{ spin: loading }" :size="16" />刷新</button>
      </div>
    </header>

    <section v-if="loading" class="directory-message" aria-live="polite">
      <LoaderCircle class="spin" :size="22" />
      <div><strong>正在加载策略</strong><span>读取系统默认策略和用户列表</span></div>
    </section>
    <section v-else-if="loadError" class="directory-message directory-message-error" role="alert">
      <AlertCircle :size="22" />
      <div><strong>{{ loadError }}</strong><span>请检查服务状态或使用管理员账户登录</span></div>
      <button class="secondary-button" type="button" @click="load"><RefreshCw :size="16" />重试</button>
    </section>

    <template v-else>
      <div class="policy-grid">
        <section class="settings-panel" aria-labelledby="default-policy-title">
          <header class="settings-panel-heading">
            <div><span class="panel-kicker">系统默认</span><h2 id="default-policy-title">默认策略</h2></div>
            <span class="policy-badge policy-badge-green">全局生效</span>
          </header>
          <p class="settings-help">所有未单独配置策略的用户都使用这里的限制。保存后立即对新的上传请求生效。</p>
          <form class="policy-form" @submit.prevent="saveDefault">
            <PolicyFields v-if="defaultDraft" id-prefix="default-policy" v-model="defaultDraft" :disabled="defaultBusy" />
            <p v-if="defaultError" class="settings-error" role="alert"><AlertCircle :size="16" />{{ defaultError }}</p>
            <p v-if="defaultMessage" class="settings-success" role="status"><CheckCircle2 :size="16" />{{ defaultMessage }}</p>
            <div class="policy-actions">
              <button class="primary-button" type="submit" :disabled="defaultBusy">
                <LoaderCircle v-if="defaultBusy" class="spin" :size="16" /><Save v-else :size="16" />{{ defaultBusy ? '正在保存' : '保存默认策略' }}
              </button>
              <button class="secondary-button" type="button" :disabled="defaultBusy" @click="resetDefaultDraft"><RotateCcw :size="15" />还原初始值</button>
            </div>
          </form>
        </section>

        <aside class="policy-side">
          <section class="settings-panel" aria-labelledby="policy-rules-title">
            <header class="settings-panel-heading"><div><span class="panel-kicker">规则说明</span><h2 id="policy-rules-title">策略如何生效</h2></div><Info :size="19" /></header>
            <ul class="policy-notes">
              <li><strong>优先级</strong>用户单独策略优先于系统默认策略。</li>
              <li><strong>0 表示不限</strong>配额、并发上传数、每日流量与每日次数为 0 时不做限制。</li>
              <li><strong>单文件上限</strong>必须大于 0；服务端也会把 0 回落到 10 GiB。</li>
              <li><strong>每日统计</strong>按服务器本地时间每天 0 点重置。</li>
              <li><strong>下载</strong>当前没有下载限速或次数策略，这些字段只覆盖上传与存储。</li>
            </ul>
          </section>

          <section class="settings-panel" aria-labelledby="policy-summary-title">
            <header class="settings-panel-heading"><div><span class="panel-kicker">当前表单</span><h2 id="policy-summary-title">默认值摘要</h2></div></header>
            <dl v-if="defaultSummary" class="policy-summary">
              <div><dt>存储配额</dt><dd>{{ defaultSummary.quota }}</dd></div>
              <div><dt>单文件上限</dt><dd>{{ defaultSummary.maxFileSize }}</dd></div>
              <div><dt>并发上传</dt><dd>{{ defaultSummary.concurrent }}</dd></div>
              <div><dt>每日流量</dt><dd>{{ defaultSummary.dailyBytes }}</dd></div>
              <div><dt>每日次数</dt><dd>{{ defaultSummary.dailyCount }}</dd></div>
            </dl>
          </section>
        </aside>
      </div>

      <section class="settings-panel policy-user-panel" aria-labelledby="user-policy-title">
        <header class="settings-panel-heading">
          <div><span class="panel-kicker">用户覆盖</span><h2 id="user-policy-title">用户单独策略</h2></div>
          <span class="policy-badge">可选</span>
        </header>
        <p class="settings-help">查看某个用户当前生效的策略。保存后会为该用户创建或更新单独策略，并覆盖系统默认值。</p>

        <div class="policy-user-toolbar">
          <label class="policy-user-select">
            <UserRoundCog :size="17" />
            <select v-model="selectedUserId" :disabled="userLoading || userBusy" aria-label="选择用户" @change="loadUserPolicy">
              <option value="" disabled>选择用户</option>
              <option v-for="item in users" :key="item.user?.id" :value="item.user?.id">{{ displayUser(item) }}</option>
            </select>
            <ChevronDown :size="15" aria-hidden="true" />
          </label>
          <button class="secondary-button" type="button" :disabled="!defaultDraft || userLoading || userBusy" @click="fillFromDefault"><ArrowDownToLine :size="15" />填入默认值</button>
          <button v-if="selectedUserId" class="secondary-button" type="button" :disabled="userLoading || userBusy" @click="loadUserPolicy"><RefreshCw :class="{ spin: userLoading }" :size="15" />重新读取</button>
        </div>

        <div v-if="userLoading" class="policy-inline-state" aria-live="polite"><LoaderCircle class="spin" :size="18" />正在读取用户策略</div>
        <div v-else-if="!selectedUserId" class="policy-inline-state">选择用户后可查看并修改其策略</div>
        <form v-else class="policy-form" @submit.prevent="saveUserPolicy">
          <PolicyFields v-if="userDraft" id-prefix="user-policy" v-model="userDraft" :disabled="userBusy" />
          <p v-if="userError" class="settings-error" role="alert"><AlertCircle :size="16" />{{ userError }}</p>
          <p v-if="userMessage" class="settings-success" role="status"><CheckCircle2 :size="16" />{{ userMessage }}</p>
          <div class="policy-actions">
            <button class="primary-button" type="submit" :disabled="userBusy">
              <LoaderCircle v-if="userBusy" class="spin" :size="16" /><Save v-else :size="16" />{{ userBusy ? '正在保存' : '保存用户策略' }}
            </button>
          </div>
        </form>
      </section>
    </template>
  </main>
</template>
