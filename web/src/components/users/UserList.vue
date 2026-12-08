<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import type { UserSummary } from '../../gen/admin/v1/admin_pb'
import type { UserSort, UserStatusFilter } from '../../types/ui'
import { formatCount } from '../../utils/format'
import { roleLabel, userInitials, userStatus, userStatusLabel } from '../../utils/user'

defineProps<{ users: UserSummary[]; total: number; selectedUserId: string; sort: UserSort; statusFilter: UserStatusFilter }>()
const emit = defineEmits<{ select: [userId: string]; 'update:sort': [value: UserSort] }>()
</script>

<template>
  <aside class="user-panel">
    <header class="panel-heading">
      <div><h2>用户</h2><span>{{ total }} 个账户</span></div>
      <label class="compact-select"><select :value="sort" aria-label="用户排序" @change="emit('update:sort', ($event.target as HTMLSelectElement).value as UserSort)"><option value="name">按名称</option><option value="folders">按文件夹数</option></select><ChevronDown :size="14" aria-hidden="true" /></label>
    </header>
    <div v-if="users.length" class="user-list">
      <button v-for="item in users" :key="item.user?.id" class="user-row" :class="{ 'user-row-selected': item.user?.id === selectedUserId, 'user-row-disabled': userStatus(item.user) === 'disabled' }" type="button" @click="emit('select', item.user?.id || '')">
        <span class="avatar">{{ userInitials(item.user) }}</span>
        <span class="user-copy"><strong>{{ item.user?.displayName || item.user?.username }}</strong><small>@{{ item.user?.username }}</small></span>
        <span class="user-meta"><span>{{ formatCount(item.folderCount) }} 个文件夹</span><small>{{ roleLabel(item.user?.role) }} · {{ userStatusLabel(userStatus(item.user)) }}</small></span>
      </button>
    </div>
    <div v-else class="panel-empty">没有匹配的用户</div>
    <footer class="user-panel-footer"><span>显示 {{ users.length }} / {{ total }}</span><span>{{ statusFilter === 'all' ? '全部状态' : userStatusLabel(statusFilter) }}</span></footer>
  </aside>
</template>
