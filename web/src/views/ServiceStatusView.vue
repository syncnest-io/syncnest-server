<script setup lang="ts">
import { AlertCircle, CheckCircle2, Clock3, Database, Gauge, LoaderCircle, RefreshCw, Server, Wifi } from '@lucide/vue'
import { useServiceStatus } from '../composables/useServiceStatus'
import { formatDateTime, formatUptime } from '../utils/format'

const service = useServiceStatus()

function statusLabel(ok: boolean): string {
  return ok ? '运行正常' : '不可用'
}

function formatCheckedAt(value: Date | null): string {
  if (!value) return '—'
  return new Intl.DateTimeFormat('zh-CN', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(value)
}
</script>

<template>
  <main id="service-status" class="workspace service-status-workspace">
    <header class="topbar service-status-topbar">
      <div><span class="eyebrow">运行监控</span><h1>服务状态</h1><p>检查管理服务、健康端点和当前运行信息</p></div>
      <button class="secondary-button" type="button" :disabled="service.refreshing.value" @click="service.load()"><LoaderCircle v-if="service.refreshing.value" class="spin" :size="16" /><RefreshCw v-else :size="16" />刷新状态</button>
    </header>

    <section v-if="service.state.value === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在检查服务状态</strong><span>正在请求管理服务和健康检查端点</span></div></section>
    <section v-else-if="service.state.value === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ service.errorMessage.value }}</strong><span>请确认服务进程仍在运行</span></div><button class="secondary-button" type="button" @click="service.load()"><RefreshCw :size="16" />重试</button></section>

    <template v-else-if="service.snapshot.value">
      <section class="service-status-summary" :class="{ 'service-status-summary-degraded': !service.healthy.value }" aria-live="polite">
        <span class="service-status-summary-icon"><CheckCircle2 v-if="service.healthy.value" :size="23" /><AlertCircle v-else :size="23" /></span>
        <div><span class="panel-kicker">当前状态</span><h2>{{ service.healthy.value ? '所有服务运行正常' : '部分服务需要关注' }}</h2><p>最近检查于 {{ formatCheckedAt(service.checkedAt.value) }}</p></div>
        <span class="service-status-summary-badge">{{ service.healthy.value ? '正常' : '异常' }}</span>
      </section>

      <section class="service-status-grid" aria-label="服务检查结果">
        <article class="service-status-card">
          <header><span class="service-status-card-icon service-status-card-icon-green"><Server :size="19" /></span><span><strong>管理服务 RPC</strong><small>AdminService / GetSystemInfo</small></span><span class="service-status-pill" :class="{ 'service-status-pill-bad': !service.snapshot.value.rpc.ok }"><i></i>{{ statusLabel(service.snapshot.value.rpc.ok) }}</span></header>
          <dl><div><dt>响应状态</dt><dd>{{ service.snapshot.value.rpc.status ?? '—' }}</dd></div><div><dt>服务名称</dt><dd>{{ service.snapshot.value.info?.serviceName || 'syncnest-admin' }}</dd></div><div><dt>版本</dt><dd>{{ service.snapshot.value.info?.version || 'development' }}</dd></div></dl>
          <p v-if="service.snapshot.value.rpc.error" class="service-status-error">{{ service.snapshot.value.rpc.error }}</p>
        </article>

        <article class="service-status-card">
          <header><span class="service-status-card-icon service-status-card-icon-blue"><Wifi :size="19" /></span><span><strong>健康检查端点</strong><small>GET /healthz</small></span><span class="service-status-pill" :class="{ 'service-status-pill-bad': !service.snapshot.value.healthz.ok }"><i></i>{{ statusLabel(service.snapshot.value.healthz.ok) }}</span></header>
          <dl><div><dt>HTTP 状态</dt><dd>{{ service.snapshot.value.healthz.status ?? '—' }}</dd></div><div><dt>响应延迟</dt><dd>{{ service.snapshot.value.healthz.latencyMs === null ? '—' : `${service.snapshot.value.healthz.latencyMs} ms` }}</dd></div><div><dt>检查时间</dt><dd>{{ formatCheckedAt(service.checkedAt.value) }}</dd></div></dl>
          <p v-if="service.snapshot.value.healthz.error" class="service-status-error">{{ service.snapshot.value.healthz.error }}</p>
        </article>
      </section>

      <section class="service-runtime-panel" aria-labelledby="service-runtime-title">
        <header><div><span class="panel-kicker">进程信息</span><h2 id="service-runtime-title">运行详情</h2></div><Gauge :size="19" /></header>
        <dl><div><dt><Clock3 :size="15" />启动时间</dt><dd>{{ formatDateTime(service.snapshot.value.info?.startedAt) }}</dd></div><div><dt><Gauge :size="15" />已运行</dt><dd>{{ formatUptime(service.snapshot.value.info?.startedAt) }}</dd></div><div><dt><Database :size="15" />状态采集</dt><dd>每 15 秒自动更新</dd></div></dl>
      </section>
    </template>
  </main>
</template>
