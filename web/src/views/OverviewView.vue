<script setup lang="ts">
import { AlertCircle, ChevronDown, LoaderCircle, RefreshCw } from '@lucide/vue'
import OverviewMetrics from '../components/overview/OverviewMetrics.vue'
import OverviewPanels from '../components/overview/OverviewPanels.vue'
import { useOverview } from '../composables/useOverview'
import { overviewRefreshOptions } from '../constants/overview'
import { formatDateTime } from '../utils/format'

const { state, overview, refreshing, refreshFailed, refreshInterval, errorMessage, issueCount, physicalStoragePercent, refreshLabel, load } = useOverview()
</script>

<template>
  <main id="overview" class="workspace overview-workspace">
    <header class="topbar overview-topbar">
      <div><span class="eyebrow">系统快照</span><h1>概览</h1><p>账户、内容存储与上传服务的实时运行状态</p></div>
      <div class="auto-refresh-control"><span class="auto-refresh-status" :class="{ 'auto-refresh-status-error': refreshFailed }"><i></i>{{ refreshing ? '正在更新' : refreshFailed ? '自动更新失败' : '自动刷新已开启' }}</span><label class="overview-refresh-select" title="设置自动刷新频率"><RefreshCw :class="{ spin: refreshing }" :size="15" aria-hidden="true" /><select v-model.number="refreshInterval" aria-label="自动刷新频率"><option v-for="option in overviewRefreshOptions" :key="option.value" :value="option.value">每 {{ option.label }}</option></select><ChevronDown :size="14" aria-hidden="true" /></label></div>
    </header>
    <section v-if="state === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载系统概览</strong><span>正在聚合账户、存储和上传状态</span></div></section>
    <section v-else-if="state === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ errorMessage }}</strong><span>请检查服务状态或管理员权限</span></div><button class="secondary-button" type="button" @click="load()"><RefreshCw :size="16" />重试</button></section>
    <template v-else-if="overview">
      <OverviewMetrics :overview="overview" :issue-count="issueCount" />
      <OverviewPanels :overview="overview" :issue-count="issueCount" :physical-storage-percent="physicalStoragePercent" />
      <p class="overview-generated"><span :class="{ 'refresh-live': !refreshFailed }"></span>统计生成于 {{ formatDateTime(overview.generatedAt) }} · 每 {{ refreshLabel }}自动更新</p>
    </template>
  </main>
</template>
