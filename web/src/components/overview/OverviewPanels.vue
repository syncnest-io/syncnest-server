<script setup lang="ts">
import { useRouter } from 'vue-router'
import { Activity, AlertCircle, ArrowUpToLine, CheckCircle2, Clock3, Database, Server, UserCheck } from '@lucide/vue'
import type { GetOverviewResponse } from '../../gen/admin/v1/admin_pb'
import { formatBytes, formatCount, formatDateTime, formatUptime } from '../../utils/format'

defineProps<{ overview: GetOverviewResponse; issueCount: number; physicalStoragePercent: number }>()
const router = useRouter()
</script>

<template>
  <div class="overview-grid">
    <section class="overview-panel storage-panel" aria-labelledby="storage-overview-title">
      <header class="overview-panel-heading"><div><span class="panel-kicker">存储</span><h2 id="storage-overview-title">空间与去重</h2></div><Database :size="19" /></header>
      <div class="storage-comparison"><div class="storage-value"><span>逻辑文件用量</span><strong>{{ formatBytes(overview.content?.logicalStorageBytes) }}</strong></div><div class="storage-value"><span>实际 Blob 占用</span><strong>{{ formatBytes(overview.content?.physicalStorageBytes) }}</strong></div><div class="storage-track" aria-hidden="true"><i :style="{ width: `${physicalStoragePercent}%` }"></i></div><p>实际占逻辑用量的 {{ physicalStoragePercent }}%，已通过内容复用节省 <strong>{{ formatBytes(overview.content?.deduplicatedBytes) }}</strong></p></div>
      <dl class="storage-states"><div><dt>就绪 Blob</dt><dd>{{ formatCount(overview.content?.blobCount) }}</dd></div><div><dt>等待处理</dt><dd>{{ formatCount(overview.content?.pendingBlobCount) }}</dd></div><div><dt>删除中</dt><dd>{{ formatCount(overview.content?.deletingBlobCount) }}</dd></div></dl>
    </section>
    <section class="overview-panel upload-panel" aria-labelledby="upload-overview-title">
      <header class="overview-panel-heading"><div><span class="panel-kicker">最近 24 小时</span><h2 id="upload-overview-title">上传运行情况</h2></div><Activity :size="19" /></header>
      <div class="upload-primary"><span class="metric-icon metric-icon-blue"><Clock3 :size="18" /></span><div><strong>{{ formatCount(overview.uploads?.activeCount) }}</strong><span>当前进行中的上传</span></div></div>
      <dl class="upload-outcomes"><div><dt><i class="outcome-dot outcome-good"></i>已完成</dt><dd>{{ formatCount(overview.uploads?.completed24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-bad"></i>失败</dt><dd>{{ formatCount(overview.uploads?.failed24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-muted"></i>已过期</dt><dd>{{ formatCount(overview.uploads?.expired24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-muted"></i>已取消</dt><dd>{{ formatCount(overview.uploads?.aborted24hCount) }}</dd></div></dl>
      <button class="overview-link-button" type="button" @click="router.push({ name: 'transfers' })">查看传输活动<ArrowUpToLine :size="15" /></button>
    </section>
    <section class="overview-panel attention-panel" aria-labelledby="attention-title">
      <header class="overview-panel-heading"><div><span class="panel-kicker">待处理</span><h2 id="attention-title">异常提醒</h2></div><AlertCircle :size="19" /></header>
      <div v-if="issueCount === 0" class="overview-empty-state"><CheckCircle2 :size="24" /><strong>运行正常</strong><span>当前没有失败 Blob 或上传异常</span></div>
      <div v-else class="attention-list">
        <div v-if="overview.content?.failedBlobCount" class="attention-row"><span class="attention-icon"><Database :size="16" /></span><span><strong>{{ formatCount(overview.content.failedBlobCount) }} 个 Blob 处理失败</strong><small>需要检查对象存储和校验日志</small></span><AlertCircle :size="16" /></div>
        <div v-if="overview.content?.pendingBlobCount" class="attention-row"><span class="attention-icon attention-icon-warn"><Clock3 :size="16" /></span><span><strong>{{ formatCount(overview.content.pendingBlobCount) }} 个 Blob 等待就绪</strong><small>持续积压时应检查上传完成流程</small></span><Clock3 :size="16" /></div>
        <button v-if="overview.uploads?.failed24hCount" type="button" @click="router.push({ name: 'transfers' })"><span class="attention-icon"><ArrowUpToLine :size="16" /></span><span><strong>{{ formatCount(overview.uploads.failed24hCount) }} 个上传在 24 小时内失败</strong><small>打开传输活动查看具体文件和用户</small></span><Activity :size="16" /></button>
        <button v-if="overview.uploads?.expired24hCount" type="button" @click="router.push({ name: 'transfers' })"><span class="attention-icon attention-icon-warn"><Clock3 :size="16" /></span><span><strong>{{ formatCount(overview.uploads.expired24hCount) }} 个上传已过期</strong><small>可能由客户端中断或网络问题导致</small></span><Activity :size="16" /></button>
      </div>
    </section>
    <section class="overview-panel system-panel" aria-labelledby="system-title">
      <header class="overview-panel-heading"><div><span class="panel-kicker">服务</span><h2 id="system-title">运行状态</h2></div><Server :size="19" /></header>
      <div class="system-health"><span class="health-indicator"></span><div><strong>管理服务可用</strong><span>{{ overview.system?.serviceName || 'syncnest-admin' }}</span></div></div>
      <dl class="system-facts"><div><dt>版本</dt><dd>{{ overview.system?.version || 'development' }}</dd></div><div><dt>已运行</dt><dd>{{ formatUptime(overview.system?.startedAt) }}</dd></div><div><dt>启动时间</dt><dd>{{ formatDateTime(overview.system?.startedAt) }}</dd></div><div><dt>管理员</dt><dd><UserCheck :size="14" />{{ formatCount(overview.users?.adminCount) }}</dd></div></dl>
    </section>
  </div>
</template>
