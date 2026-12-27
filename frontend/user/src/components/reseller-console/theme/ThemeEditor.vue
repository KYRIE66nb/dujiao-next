<template>
  <Card class="p-5">
    <ResellerSegmented v-model="section" :options="sections" :label="t('resellerConsole.theme.editor.title')" />

    <div v-if="section === 'look'" class="mt-5 space-y-6">
      <div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-semibold">{{ t('resellerConsole.theme.colors.title') }}</h3>
          <ResellerSegmented v-model="mode" :options="modes" :label="t('resellerConsole.theme.colors.title')" />
        </div>
        <div class="mt-2 divide-y">
          <ThemeColorField
            v-for="key in THEME_COLOR_KEYS"
            :key="`${mode}-${key}`"
            :model-value="theme[mode][key]"
            :fallback="defaults[mode][key]"
            :label="t(`resellerConsole.theme.colors.${key}`)"
            :hint="t(`resellerConsole.theme.colors.${key}Hint`)"
            @update:model-value="setColor(key, $event)"
          />
        </div>
        <p v-if="lowContrast" class="mt-2 flex items-start gap-1.5 text-xs text-warning" role="status">
          <TriangleAlert class="mt-px h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          {{ t('resellerConsole.theme.colors.lowContrast') }}
        </p>
      </div>

      <div v-for="option in choices" :key="option.key">
        <h3 class="mb-2 text-sm font-semibold">{{ option.title }}</h3>
        <ResellerSegmented
          :model-value="theme[option.key]"
          :options="option.options"
          :label="option.title"
          @update:model-value="theme = { ...theme, [option.key]: $event }"
        />
      </div>
    </div>

    <div v-else-if="section === 'blocks'" class="mt-5">
      <ResellerSegmented v-model="block" :options="blocks" :label="t('resellerConsole.theme.blocks.title')" />
      <p class="mb-3 mt-2 text-xs text-muted-foreground">{{ t(`resellerConsole.theme.blocks.${block}Hint`) }}</p>
      <ThemeCodeField
        :key="block"
        :model-value="theme.blocks[block]"
        :label="t(`resellerConsole.theme.blocks.${block}`)"
        :placeholder="t('resellerConsole.theme.blocks.placeholder')"
        :sample="samples[block]"
        :image-snippet="htmlImage"
        @update:model-value="theme = { ...theme, blocks: { ...theme.blocks, [block]: $event } }"
      />
      <p class="mt-3 text-xs leading-relaxed text-muted-foreground">{{ t('resellerConsole.theme.blocks.rules') }}</p>
    </div>

    <div v-else class="mt-5">
      <ThemeCodeField
        :model-value="theme.css"
        :label="t('resellerConsole.theme.css.title')"
        :placeholder="t('resellerConsole.theme.css.placeholder')"
        :image-snippet="cssImage"
        @update:model-value="theme = { ...theme, css: $event }"
      />
      <p class="mt-3 text-xs leading-relaxed text-muted-foreground">{{ t('resellerConsole.theme.css.hooks') }}</p>
      <p class="mt-2 text-xs leading-relaxed text-muted-foreground">{{ t('resellerConsole.theme.css.rules') }}</p>
    </div>
  </Card>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Moon, Sun, TriangleAlert } from 'lucide-vue-next'
import { Card } from '@/components/ui/card'
import type { StorefrontThemeData, StorefrontThemePalette } from '../../../api'
import {
  contrastRatio,
  TEMPLATE_PALETTES,
  THEME_BLOCK_KEYS,
  THEME_COLOR_KEYS,
  THEME_COLOR_MODES,
  THEME_FONTS,
  THEME_RADII,
  type BuiltinThemeBase,
} from '../../../utils/storefrontTheme'
import ResellerSegmented from '../ResellerSegmented.vue'
import ThemeCodeField from './ThemeCodeField.vue'
import ThemeColorField from './ThemeColorField.vue'

const props = defineProps<{
  /** 实际生效的模板；草稿选了「跟随主站」时是主站当前的模板 */
  template: BuiltinThemeBase
}>()
const theme = defineModel<StorefrontThemeData>({ required: true })
const mode = defineModel<'light' | 'dark'>('mode', { required: true })

const { t } = useI18n()

type Section = 'look' | 'blocks' | 'css'
type BlockKey = (typeof THEME_BLOCK_KEYS)[number]

const section = ref<Section>('look')
const block = ref<BlockKey>('home_top')

const sections = computed(() =>
  (['look', 'blocks', 'css'] as const).map((value) => ({ value, label: t(`resellerConsole.theme.editor.${value}`) })),
)
const modes = computed(() => [
  { value: 'light' as const, label: t('resellerConsole.theme.mode.light'), icon: Sun },
  { value: 'dark' as const, label: t('resellerConsole.theme.mode.dark'), icon: Moon },
])
const blocks = computed(() => THEME_BLOCK_KEYS.map((value) => ({ value, label: t(`resellerConsole.theme.blocks.${value}`) })))

const optionsOf = (group: string, values: readonly string[]) =>
  values.map((value) => ({ value, label: t(`resellerConsole.theme.${group}.${value || 'default'}`) }))
const choices = computed(() => [
  { key: 'radius' as const, title: t('resellerConsole.theme.radius.title'), options: optionsOf('radius', THEME_RADII) },
  { key: 'font' as const, title: t('resellerConsole.theme.font.title'), options: optionsOf('font', THEME_FONTS) },
  { key: 'color_mode' as const, title: t('resellerConsole.theme.mode.title'), options: optionsOf('mode', THEME_COLOR_MODES) },
])

const htmlImage = (url: string) => `<img src="${url}" alt="">`
const cssImage = (url: string) => `url("${url}")`

const defaults = computed(() => TEMPLATE_PALETTES[props.template])

const setColor = (key: keyof StorefrontThemePalette, value: string) => {
  theme.value = { ...theme.value, [mode.value]: { ...theme.value[mode.value], [key]: value } }
}

const lowContrast = computed(() => {
  const pick = (key: keyof StorefrontThemePalette) => theme.value[mode.value][key] || defaults.value[mode.value][key]
  return contrastRatio(pick('text'), pick('page')) < 4.5 || contrastRatio(pick('text'), pick('surface')) < 4.5
})

// 示例只用风格变量取色，换配色或切明暗都能跟着变
const samples = computed<Record<BlockKey, string>>(() => ({
  home_top:
    `<div style="padding: 32px; background: var(--ui-accent); color: var(--ui-text-on-accent); border-radius: var(--ui-radius-lg)">\n` +
    `  <h2 style="font-size: 28px">${t('resellerConsole.theme.samples.heroTitle')}</h2>\n` +
    `  <p>${t('resellerConsole.theme.samples.heroText')}</p>\n` +
    `</div>`,
  home_bottom:
    `<h2>${t('resellerConsole.theme.samples.helpTitle')}</h2>\n` +
    `<p style="color: var(--ui-text-muted)">${t('resellerConsole.theme.samples.helpText')}</p>`,
  footer: `<p style="text-align: center; color: var(--ui-text-muted)">${t('resellerConsole.theme.samples.footerText')}</p>`,
}))
</script>
