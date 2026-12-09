<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpToLine, ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from '@lucide/vue'
import type { TransferActivity } from '../../gen/admin/v1/admin_pb'
import { formatBytes, formatDateTime, formatRelative } from '../../utils/format'
import { transferOwner, transferProgress, transferStatusLabel } from '../../utils/transfer'

const props = defineProps<{
  activities: TransferActivity[]
  total: number
  filteredTotal: number
  page: number
  pageSize: number
  totalPages: number
}>()
const emit = defineEmits<{
  'update:page': [value: number]
  'update:page-size': [value: number]
}>()

const firstVisible = computed(() => (props.page - 1) * props.pageSize + 1)
const lastVisible = computed(() => Math.min(props.page * props.pageSize, props.filteredTotal))
</script>

<template>
  <section class="transfer-section" aria-labelledby="transfer-list-title">
    <header class="transfer-section-heading"><div><h2 id="transfer-list-title">最近活动</h2><p>按创建时间从新到旧排列</p></div><span>{{ filteredTotal === total ? `${filteredTotal} 条` : `${filteredTotal} / ${total} 条` }}</span></header>
    <div v-if="!activities.length" class="transfer-empty"><ArrowUpToLine :size="25" /><strong>{{ total ? '没有匹配的活动' : '暂无上传活动' }}</strong><span>{{ total ? '尝试调整搜索词或状态筛选' : '桌面客户端开始上传后，任务会显示在这里' }}</span></div>
    <template v-else>
      <div class="transfer-table" role="table" aria-label="传输活动列表">
        <div class="transfer-table-head" role="row"><span role="columnheader">文件</span><span role="columnheader">用户</span><span role="columnheader">进度</span><span role="columnheader">大小</span><span role="columnheader">创建时间</span><span role="columnheader">状态</span></div>
        <div v-for="item in activities" :key="item.id" class="transfer-row" role="row">
          <div class="transfer-file" role="cell"><span class="transfer-file-icon"><ArrowUpToLine :size="18" /></span><span><strong>{{ item.fileName || '未命名文件' }}</strong><small>上传 ID {{ item.id }} · 文件夹 {{ item.folderId }}</small></span></div>
          <div class="transfer-owner" role="cell"><strong>{{ transferOwner(item) }}</strong><small>@{{ item.ownerUsername || item.ownerId }}</small></div>
          <div class="transfer-progress" role="cell"><div><i :style="{ width: `${transferProgress(item)}%` }"></i></div><span>{{ transferProgress(item) }}%</span></div>
          <span class="tabular transfer-size" role="cell">{{ formatBytes(item.transferredBytes) }} / {{ formatBytes(item.expectedBytes) }}</span>
          <span class="transfer-time" role="cell" :title="formatDateTime(item.createdAt)">{{ formatRelative(item.createdAt) }}</span>
          <span role="cell"><span class="transfer-status" :class="`transfer-status-${item.status}`"><i></i>{{ transferStatusLabel(item.status) }}</span></span>
        </div>
      </div>
      <footer class="transfer-pagination">
        <span>显示 {{ firstVisible }}-{{ lastVisible }} / {{ filteredTotal }}</span>
        <div class="transfer-page-size">
          <label for="transfer-page-size">每页</label>
          <select id="transfer-page-size" :value="pageSize" @change="emit('update:page-size', Number(($event.target as HTMLSelectElement).value))">
            <option :value="10">10 条</option>
            <option :value="20">20 条</option>
            <option :value="50">50 条</option>
          </select>
        </div>
        <nav class="transfer-page-controls" aria-label="最近活动分页">
          <button type="button" :disabled="page === 1" title="第一页" aria-label="第一页" @click="emit('update:page', 1)"><ChevronsLeft :size="16" /></button>
          <button type="button" :disabled="page === 1" title="上一页" aria-label="上一页" @click="emit('update:page', page - 1)"><ChevronLeft :size="16" /></button>
          <span>第 {{ page }} / {{ totalPages }} 页</span>
          <button type="button" :disabled="page === totalPages" title="下一页" aria-label="下一页" @click="emit('update:page', page + 1)"><ChevronRight :size="16" /></button>
          <button type="button" :disabled="page === totalPages" title="最后一页" aria-label="最后一页" @click="emit('update:page', totalPages)"><ChevronsRight :size="16" /></button>
        </nav>
      </footer>
    </template>
  </section>
</template>
