<template>
  <div class="flex items-center gap-3 py-2.5">
    <input
      type="color"
      class="h-9 w-9 shrink-0 cursor-pointer rounded-lg border bg-transparent p-0.5"
      :value="model || fallback"
      :aria-label="label"
      @input="model = ($event.target as HTMLInputElement).value"
    />
    <div class="min-w-0 flex-1">
      <p class="text-sm font-medium">{{ label }}</p>
      <p class="text-xs text-muted-foreground">{{ hint }}</p>
    </div>
    <Button v-if="model" type="button" variant="ghost" size="sm" :aria-label="`${t('resellerConsole.theme.colors.reset')} ${label}`" @click="model = ''">
      {{ t('resellerConsole.theme.colors.reset') }}
    </Button>
    <Input
      class="w-28 shrink-0 font-mono"
      :class="invalid && 'border-destructive'"
      :model-value="text"
      :placeholder="fallback"
      maxlength="7"
      :aria-label="`${label} HEX`"
      :aria-invalid="invalid"
      @update:model-value="onText"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

defineProps<{ label: string; hint: string; fallback: string }>()
const model = defineModel<string>({ required: true })

const { t } = useI18n()
const text = ref(model.value)
const invalid = ref(false)

watch(model, (value) => {
  text.value = value
  invalid.value = false
})

// 只有完整的色值才写回，输入到一半时保留上一个有效颜色
const onText = (value: string | number) => {
  const raw = String(value).trim().toLowerCase()
  text.value = raw
  const normalized = raw && !raw.startsWith('#') ? `#${raw}` : raw
  const valid = normalized === '' || /^#[0-9a-f]{6}$/.test(normalized)
  invalid.value = !valid
  if (valid) model.value = normalized
}
</script>
