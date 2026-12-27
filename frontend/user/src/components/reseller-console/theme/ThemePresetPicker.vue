<template>
  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6" role="group" :aria-label="t('resellerConsole.theme.presets.title')">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      class="flex flex-col overflow-hidden rounded-xl border-2 bg-card text-left transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground"
      :class="model === option.value ? 'border-foreground' : 'border-border hover:border-hairline-strong'"
      :aria-pressed="model === option.value"
      @click="model = option.value"
    >
      <ThemeThumbnail v-if="isBuiltinThemeBase(option.value)" :base="option.value" />
      <span v-else class="grid aspect-[8/5] w-full place-items-center bg-muted text-muted-foreground"><Link2 class="h-6 w-6" aria-hidden="true" /></span>
      <span class="flex w-full flex-1 flex-col px-3 py-2.5">
        <span class="flex items-center gap-1.5 text-sm font-semibold">
          <Check v-if="model === option.value" class="h-4 w-4 shrink-0" aria-hidden="true" />
          {{ option.name }}
        </span>
        <span class="mt-0.5 text-xs leading-relaxed text-muted-foreground">{{ option.description }}</span>
      </span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Link2 } from 'lucide-vue-next'
import { BUILTIN_THEME_BASES, isBuiltinThemeBase } from '../../../utils/storefrontTheme'
import ThemeThumbnail from './ThemeThumbnail.vue'

/** 选中的内置风格；空字符串表示跟随主站 */
const model = defineModel<string>({ required: true })

const { t } = useI18n()

const options = computed(() =>
  [...BUILTIN_THEME_BASES, ''].map((value) => ({
    value,
    name: t(`resellerConsole.theme.presets.${value || 'follow'}.name`),
    description: t(`resellerConsole.theme.presets.${value || 'follow'}.description`),
  })),
)
</script>
