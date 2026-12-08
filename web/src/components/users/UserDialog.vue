<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { Eye, EyeOff, LoaderCircle, Pencil, Save, ShieldCheck, UsersRound, X } from '@lucide/vue'
import { Code, ConnectError } from '../../api/connect'
import { usersApi } from '../../api/users'
import type { User } from '../../gen/admin/v1/admin_pb'
import type { UserFormMode } from '../../types/ui'
import { userStatus } from '../../utils/user'

const props = defineProps<{ open: boolean; mode: UserFormMode; selectedUser?: User; currentUser?: User | null }>()
const emit = defineEmits<{ close: []; saved: [user: User, requiresLogin: boolean] }>()
const submitting = ref(false)
const errorMessage = ref('')
const showPassword = ref(false)
const form = reactive({ id: '', username: '', displayName: '', role: 'user', status: 'enabled', password: '' })

watch(() => props.open, (open) => {
  if (!open) return
  const selected = props.mode === 'edit' ? props.selectedUser : undefined
  Object.assign(form, {
    id: selected?.id ?? '',
    username: selected?.username ?? '',
    displayName: selected?.displayName ?? '',
    role: selected?.role ?? 'user',
    status: selected ? userStatus(selected) : 'enabled',
    password: '',
  })
  showPassword.value = false
  errorMessage.value = ''
}, { immediate: true })

function close() {
  if (!submitting.value) emit('close')
}

async function submit() {
  if (submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  try {
    const saved = props.mode === 'create'
      ? await usersApi.create({ username: form.username, password: form.password, displayName: form.displayName, role: form.role })
      : await usersApi.update({ userId: form.id, password: form.password, displayName: form.displayName, role: form.role, status: form.status })
    emit('saved', saved, saved.id === props.currentUser?.id && Boolean(form.password))
  } catch (error) {
    if (error instanceof ConnectError) {
      if (error.code === Code.AlreadyExists) errorMessage.value = '该用户名已存在，请更换后重试'
      else if (error.code === Code.FailedPrecondition) errorMessage.value = '不能停用当前账户或取消其管理员角色'
      else if (error.code === Code.InvalidArgument) errorMessage.value = '请检查账户信息后重试'
      else if (error.code === Code.NotFound) errorMessage.value = '该用户已不存在，请刷新列表'
      else errorMessage.value = '保存失败，请稍后重试'
    } else errorMessage.value = '保存失败，请稍后重试'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="dialog-backdrop" @click.self="close" @keydown.esc="close">
      <section class="user-dialog" role="dialog" aria-modal="true" :aria-labelledby="mode === 'create' ? 'create-user-title' : 'edit-user-title'">
        <header class="dialog-header"><div><span class="eyebrow">账户管理</span><h2 :id="mode === 'create' ? 'create-user-title' : 'edit-user-title'">{{ mode === 'create' ? '新建用户' : '编辑用户' }}</h2><p>{{ mode === 'create' ? '创建可登录桌面客户端的账户' : `更新 @${form.username} 的账户设置` }}</p></div><button class="icon-button" type="button" title="关闭" aria-label="关闭" @click="close"><X :size="19" /></button></header>
        <form class="user-form" @submit.prevent="submit">
          <div class="dialog-fields">
            <div class="field-group"><label for="managed-username">用户名</label><div class="input-wrap"><UsersRound :size="18" aria-hidden="true" /><input id="managed-username" v-model.trim="form.username" autocomplete="off" placeholder="例如 linyu" :disabled="mode === 'edit'" required autofocus /></div></div>
            <div class="field-group"><label for="managed-display-name">显示名称</label><div class="input-wrap"><Pencil :size="17" aria-hidden="true" /><input id="managed-display-name" v-model.trim="form.displayName" autocomplete="off" placeholder="用户显示名称" required /></div></div>
            <div class="field-group"><label for="managed-password">{{ mode === 'create' ? '初始密码' : '重置密码' }}<span v-if="mode === 'edit'">留空则不修改</span></label><div class="input-wrap"><ShieldCheck :size="18" aria-hidden="true" /><input id="managed-password" v-model="form.password" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :placeholder="mode === 'create' ? '设置初始密码' : '输入新密码'" :required="mode === 'create'" /><button class="icon-button" type="button" :title="showPassword ? '隐藏密码' : '显示密码'" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword"><EyeOff v-if="showPassword" :size="18" /><Eye v-else :size="18" /></button></div></div>
            <fieldset class="form-fieldset"><legend>角色</legend><div class="segmented-control" :class="{ 'control-disabled': form.id === currentUser?.id }"><button type="button" :class="{ active: form.role === 'user' }" :disabled="form.id === currentUser?.id" @click="form.role = 'user'">普通用户</button><button type="button" :class="{ active: form.role === 'admin' }" :disabled="form.id === currentUser?.id" @click="form.role = 'admin'">管理员</button></div></fieldset>
            <div v-if="mode === 'edit'" class="status-control"><div><strong>允许登录</strong><span>{{ form.id === currentUser?.id ? '当前账户必须保持启用' : '停用后，该用户的现有会话会失效' }}</span></div><label class="switch"><input v-model="form.status" type="checkbox" true-value="enabled" false-value="disabled" :disabled="form.id === currentUser?.id" /><span aria-hidden="true"></span></label></div>
          </div>
          <p v-if="errorMessage" class="error-message dialog-error" role="alert">{{ errorMessage }}</p>
          <footer class="dialog-footer"><button class="dialog-cancel" type="button" @click="close">取消</button><button class="dialog-primary" type="submit" :disabled="submitting"><LoaderCircle v-if="submitting" class="spin" :size="17" /><Save v-else :size="17" />{{ submitting ? '正在保存' : '保存用户' }}</button></footer>
        </form>
      </section>
    </div>
  </Teleport>
</template>
