<script setup lang="ts">
import { AlertCircle, Folder, FolderSync, HardDrive, LoaderCircle, Pencil, ShieldCheck, UsersRound } from '@lucide/vue'
import type { UserFolder, UserSummary } from '../../gen/admin/v1/admin_pb'
import type { LoadState } from '../../types/ui'
import { formatBytes, formatCount, formatDate, formatRelative } from '../../utils/format'
import { roleLabel, userInitials, userStatus, userStatusLabel } from '../../utils/user'

defineProps<{ summary?: UserSummary; folders: UserFolder[]; folderState: LoadState }>()
const emit = defineEmits<{ edit: []; reloadFolders: [userId: string] }>()
</script>

<template>
  <div v-if="summary" class="detail-panel">
    <section class="profile-band" aria-labelledby="selected-user">
      <div class="profile-identity"><span class="avatar avatar-large">{{ userInitials(summary.user) }}</span><div><div class="name-line"><h2 id="selected-user">{{ summary.user?.displayName || summary.user?.username }}</h2><span class="role-badge"><ShieldCheck :size="14" />{{ roleLabel(summary.user?.role) }}</span></div><p>@{{ summary.user?.username }} · ID {{ summary.user?.id }}</p></div></div>
      <button class="profile-edit-button" type="button" title="编辑用户资料和账户状态" @click="emit('edit')"><Pencil :size="16" />编辑用户</button>
      <dl class="profile-facts"><div><dt>账户状态</dt><dd :class="userStatus(summary.user) === 'disabled' ? 'status-muted' : 'status-good'"><span></span>{{ userStatusLabel(userStatus(summary.user)) }}</dd></div><div><dt>创建时间</dt><dd>{{ formatDate(summary.createdAt) }}</dd></div><div><dt>内容更新</dt><dd>{{ formatRelative(summary.lastContentUpdatedAt) }}</dd></div></dl>
    </section>
    <section class="metrics" aria-label="用户存储概况">
      <div><span class="metric-icon metric-icon-green"><FolderSync :size="18" /></span><span><strong>{{ formatCount(summary.folderCount) }}</strong><small>已添加文件夹</small></span></div>
      <div><span class="metric-icon metric-icon-blue"><HardDrive :size="18" /></span><span><strong>{{ formatBytes(summary.storageBytes) }}</strong><small>已用空间</small></span></div>
      <div><span class="metric-icon metric-icon-amber"><Folder :size="18" /></span><span><strong>{{ formatCount(summary.fileCount) }}</strong><small>文件总数</small></span></div>
    </section>
    <section class="folder-section" aria-labelledby="folder-title">
      <header class="folder-heading"><div><h2 id="folder-title">已添加文件夹</h2><p>此用户在桌面客户端中添加的根目录</p></div><span class="folder-total">{{ folders.length }} 个目录</span></header>
      <div v-if="folderState === 'loading'" class="folder-message" aria-live="polite"><LoaderCircle class="spin" :size="20" />正在加载文件夹</div>
      <div v-else-if="folderState === 'error'" class="folder-message folder-message-error" role="alert"><AlertCircle :size="20" />文件夹加载失败<button type="button" @click="emit('reloadFolders', summary.user?.id || '')">重试</button></div>
      <div v-else-if="!folders.length" class="folder-message"><Folder :size="21" />该用户尚未添加文件夹</div>
      <div v-else class="folder-table" role="table" aria-label="已添加文件夹列表">
        <div class="folder-table-head" role="row"><span role="columnheader">文件夹</span><span role="columnheader">文件</span><span role="columnheader">大小</span><span role="columnheader">内容更新</span><span role="columnheader">修订</span><span role="columnheader">状态</span></div>
        <div v-for="item in folders" :key="item.id" class="folder-row" role="row"><div class="folder-name" role="cell"><span class="folder-icon"><Folder :size="19" /></span><span><strong>{{ item.name }}</strong><small>目录 ID {{ item.id }}</small></span></div><span class="tabular" role="cell">{{ formatCount(item.fileCount) }}</span><span class="tabular" role="cell">{{ formatBytes(item.storageBytes) }}</span><span role="cell">{{ formatRelative(item.updatedAt || item.clientUpdatedAt) }}</span><span class="tabular" role="cell">#{{ formatCount(item.revision) }}</span><span role="cell"><span class="sync-state"><i></i>已收录</span></span></div>
      </div>
    </section>
  </div>
  <div v-else class="detail-empty"><UsersRound :size="26" /><strong>暂无用户</strong><span>创建用户后，其文件夹信息会显示在这里</span></div>
</template>
