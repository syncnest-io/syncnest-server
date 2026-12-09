<script setup lang="ts">
import { Activity, AlertCircle, CheckCircle2, ChevronDown, Clock3, LoaderCircle, RefreshCw, Search } from '@lucide/vue'
import TransferTable from '../components/transfers/TransferTable.vue'
import { useTransfers } from '../composables/useTransfers'
import { formatCount } from '../utils/format'

const transfers = useTransfers()
</script>

<template>
  <main id="transfers" class="workspace transfer-workspace">
    <header class="topbar transfer-topbar">
      <div><span class="eyebrow">运行记录</span><h1>传输活动</h1><p>查看桌面客户端最近的文件上传进度与结果</p></div>
      <div class="topbar-actions"><label class="global-search"><Search :size="17" /><input v-model="transfers.query.value" type="search" placeholder="搜索文件或用户" aria-label="搜索传输活动" /></label><label class="role-filter"><select v-model="transfers.status.value" aria-label="按传输状态筛选"><option value="all">全部状态</option><option value="active">进行中</option><option value="completed">已完成</option><option value="problem">异常</option></select><ChevronDown :size="15" aria-hidden="true" /></label><button class="secondary-button transfer-refresh" type="button" :disabled="transfers.state.value === 'loading'" @click="transfers.load"><LoaderCircle v-if="transfers.state.value === 'loading'" class="spin" :size="16" /><RefreshCw v-else :size="16" />刷新</button></div>
    </header>
    <div class="overview-strip transfer-notice"><div class="overview-copy"><span class="live-dot"></span><strong>上传活动</strong><span>显示最近 {{ transfers.activities.value.length }} 条记录</span></div><span>下载审计尚未启用</span></div>
    <section class="transfer-metrics" aria-label="传输活动概况">
      <div><span class="metric-icon metric-icon-blue"><Activity :size="18" /></span><span><strong>{{ formatCount(transfers.activities.value.length) }}</strong><small>最近记录</small></span></div>
      <div><span class="metric-icon metric-icon-amber"><Clock3 :size="18" /></span><span><strong>{{ formatCount(transfers.activeCount.value) }}</strong><small>进行中</small></span></div>
      <div><span class="metric-icon metric-icon-green"><CheckCircle2 :size="18" /></span><span><strong>{{ formatCount(transfers.completedCount.value) }}</strong><small>已完成</small></span></div>
      <div><span class="metric-icon metric-icon-red"><AlertCircle :size="18" /></span><span><strong>{{ formatCount(transfers.problemCount.value) }}</strong><small>异常或取消</small></span></div>
    </section>
    <section v-if="transfers.state.value === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载传输活动</strong><span>正在读取最近的上传会话</span></div></section>
    <section v-else-if="transfers.state.value === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ transfers.errorMessage.value }}</strong><span>请检查服务状态或管理员权限</span></div><button class="secondary-button" type="button" @click="transfers.load"><RefreshCw :size="16" />重试</button></section>
    <TransferTable
      v-else
      :activities="transfers.paginatedActivities.value"
      :total="transfers.activities.value.length"
      :filtered-total="transfers.filteredActivities.value.length"
      :page="transfers.page.value"
      :page-size="transfers.pageSize.value"
      :total-pages="transfers.totalPages.value"
      @update:page="transfers.setPage"
      @update:page-size="transfers.setPageSize"
    />
  </main>
</template>
