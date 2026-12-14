<script setup lang="ts">
import { computed } from 'vue'
import type { PolicyDraft } from '../../utils/policy'

const props = defineProps<{
  idPrefix: string
  modelValue: PolicyDraft
  disabled?: boolean
}>()

const emit = defineEmits<{ 'update:modelValue': [value: PolicyDraft] }>()

function update(key: keyof PolicyDraft, value: string | number) {
  emit('update:modelValue', { ...props.modelValue, [key]: String(value) })
}

const quota = computed<string>({
  get: () => props.modelValue.quotaGiB,
  set: (value) => update('quotaGiB', value),
})

const maxFileSize = computed<string>({
  get: () => props.modelValue.maxFileSizeGiB,
  set: (value) => update('maxFileSizeGiB', value),
})

const concurrentUploads = computed<string>({
  get: () => props.modelValue.maxConcurrentUploads,
  set: (value) => update('maxConcurrentUploads', value),
})

const dailyUploadBytes = computed<string>({
  get: () => props.modelValue.dailyUploadGiB,
  set: (value) => update('dailyUploadGiB', value),
})

const dailyUploadCount = computed<string>({
  get: () => props.modelValue.dailyUploadCount,
  set: (value) => update('dailyUploadCount', value),
})
</script>

<template>
  <div class="settings-form policy-fields">
    <div class="field-group">
      <label :for="`${idPrefix}-quota`">存储配额</label>
      <div class="policy-input">
        <input :id="`${idPrefix}-quota`" v-model="quota" type="number" min="0" step="any" inputmode="decimal" :disabled="disabled" />
        <span>GiB</span>
      </div>
      <small>用户全部内容可占用的总空间，0 表示不限</small>
    </div>

    <div class="field-group">
      <label :for="`${idPrefix}-max-file-size`">单文件上限</label>
      <div class="policy-input">
        <input :id="`${idPrefix}-max-file-size`" v-model="maxFileSize" type="number" min="0.1" step="any" inputmode="decimal" :disabled="disabled" />
        <span>GiB</span>
      </div>
      <small>必须大于 0；服务端会把 0 回落到 10 GiB</small>
    </div>

    <div class="field-group">
      <label :for="`${idPrefix}-concurrent-uploads`">并发上传数</label>
      <div class="policy-input">
        <input :id="`${idPrefix}-concurrent-uploads`" v-model="concurrentUploads" type="number" min="0" step="1" inputmode="numeric" :disabled="disabled" />
        <span>个</span>
      </div>
      <small>同时进行中的上传会话上限，0 表示不限</small>
    </div>

    <div class="field-group">
      <label :for="`${idPrefix}-daily-bytes`">每日上传流量</label>
      <div class="policy-input">
        <input :id="`${idPrefix}-daily-bytes`" v-model="dailyUploadBytes" type="number" min="0" step="any" inputmode="decimal" :disabled="disabled" />
        <span>GiB</span>
      </div>
      <small>每个自然日累计可上传的字节数，0 表示不限</small>
    </div>

    <div class="field-group">
      <label :for="`${idPrefix}-daily-count`">每日上传次数</label>
      <div class="policy-input">
        <input :id="`${idPrefix}-daily-count`" v-model="dailyUploadCount" type="number" min="0" step="1" inputmode="numeric" :disabled="disabled" />
        <span>次</span>
      </div>
      <small>每个自然日可创建的传输次数上限，0 表示不限</small>
    </div>
  </div>
</template>
