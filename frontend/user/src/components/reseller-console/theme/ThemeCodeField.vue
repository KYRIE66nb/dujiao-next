<template>
  <div>
    <div class="mb-2 flex flex-wrap items-center gap-2">
      <Button type="button" variant="outline" size="sm" :disabled="uploading" @click="fileInput?.click()">
        <Loader2 v-if="uploading" class="animate-spin" />
        <ImagePlus v-else />
        {{ t('resellerConsole.theme.code.insertImage') }}
      </Button>
      <Button v-if="!model && sample" type="button" variant="ghost" size="sm" @click="model = sample">
        {{ t('resellerConsole.theme.code.insertSample') }}
      </Button>
      <span v-if="error" class="text-xs text-destructive" role="alert">{{ error }}</span>
    </div>
    <textarea
      ref="area"
      v-model="model"
      rows="14"
      spellcheck="false"
      autocapitalize="off"
      autocomplete="off"
      class="block w-full resize-y rounded-lg border bg-background px-3 py-2.5 font-mono text-[13px] leading-relaxed text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-foreground"
      :aria-label="label"
      :placeholder="placeholder"
    ></textarea>
    <input ref="fileInput" type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="hidden" @change="onFile" />
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ImagePlus, Loader2 } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { resellerAPI } from '../../../api'

const props = defineProps<{
  label: string
  placeholder?: string
  /** 内容为空时可一键填入的示例 */
  sample?: string
  /** 图片上传后插入光标处的代码 */
  imageSnippet: (url: string) => string
}>()
const model = defineModel<string>({ required: true })

const { t } = useI18n()
const area = ref<HTMLTextAreaElement | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const error = ref('')

const insertAtCursor = async (snippet: string) => {
  const start = area.value?.selectionStart ?? model.value.length
  const end = area.value?.selectionEnd ?? start
  model.value = model.value.slice(0, start) + snippet + model.value.slice(end)
  await nextTick()
  area.value?.focus()
  area.value?.setSelectionRange(start + snippet.length, start + snippet.length)
}

const onFile = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  uploading.value = true
  error.value = ''
  try {
    const response = await resellerAPI.uploadImage(file)
    await insertAtCursor(props.imageSnippet(response.data.data.url))
  } catch (err) {
    error.value = err instanceof Error && err.message ? err.message : t('personalCenter.reseller.siteConfig.uploadFailed')
  } finally {
    uploading.value = false
  }
}
</script>
