<template>
  <div class="space-y-5" :inert="loading">
    <ResellerSectionHeader :title="t('resellerConsole.theme.title')" :description="t('resellerConsole.theme.description')" />

    <ResellerPageState v-if="!snapshot && loading" loading :title="t('resellerConsole.common.loading')" />
    <ResellerPageState v-else-if="!snapshot" :title="t('resellerConsole.common.loadFailed')">
      <Button type="button" variant="outline" @click="load">{{ t('resellerConsole.common.retry') }}</Button>
    </ResellerPageState>

    <template v-else>
      <Card class="flex flex-wrap items-center gap-x-4 gap-y-3 p-4">
        <div class="mr-auto min-w-0">
          <ResellerStatusBadge :label="status.label" :tone="status.tone" dot />
          <p v-if="snapshot.published" class="mt-1.5 text-xs text-muted-foreground">
            {{ t('resellerConsole.theme.live', {
              name: t(`resellerConsole.theme.presets.${snapshot.published.base || 'follow'}.name`),
              time: formatResellerConsoleDate(snapshot.published_at),
            }) }}
          </p>
        </div>
        <Button v-if="snapshot.has_previous" type="button" variant="ghost" :disabled="busy" @click="rollback">
          <Undo2 />
          {{ t('resellerConsole.theme.actions.rollback') }}
        </Button>
        <Button type="button" variant="outline" :disabled="busy || !dirty" @click="save">
          {{ t('resellerConsole.theme.actions.save') }}
        </Button>
        <Button type="button" :disabled="busy || (!dirty && !snapshot.has_unpublished)" @click="publish">
          {{ t('resellerConsole.theme.actions.publish') }}
        </Button>
      </Card>

      <Alert v-if="error" variant="destructive">
        <CircleAlert class="h-4 w-4" />
        <AlertDescription>
          <p>{{ error }}</p>
          <Button v-if="conflicted" type="button" variant="outline" size="sm" class="mt-2" :disabled="busy || loading" @click="reload">
            {{ t('resellerConsole.theme.actions.reload') }}
          </Button>
        </AlertDescription>
      </Alert>
      <Alert v-for="notice in notices" :key="notice.title">
        <Info class="h-4 w-4" />
        <AlertDescription>
          <p class="font-medium">{{ notice.title }}</p>
          <ul class="mt-1.5 flex flex-wrap gap-1.5">
            <li v-for="item in notice.items" :key="item" class="max-w-full break-all rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{{ item }}</li>
          </ul>
        </AlertDescription>
      </Alert>

      <Card class="p-5">
        <h2 class="mb-3 text-sm font-bold">{{ t('resellerConsole.theme.presets.title') }}</h2>
        <ThemePresetPicker :model-value="draft.base" @update:model-value="pickBase" />
      </Card>

      <Card class="p-5">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-3">
          <div class="mr-auto min-w-0">
            <h2 class="text-sm font-bold">{{ t('resellerConsole.theme.package.title') }}</h2>
            <p class="mt-1 text-sm text-muted-foreground">{{ t('resellerConsole.theme.package.description') }}</p>
          </div>
          <Button type="button" variant="outline" :disabled="busy" @click="download">
            <Download />
            {{ t('resellerConsole.theme.actions.download') }}
          </Button>
          <Button type="button" variant="outline" :disabled="busy" @click="packageInput?.click()">
            <Upload />
            {{ t('resellerConsole.theme.actions.upload') }}
          </Button>
          <input ref="packageInput" type="file" accept=".zip,application/zip" class="hidden" @change="onPackage" />
        </div>
        <details class="mt-4 text-sm">
          <summary class="cursor-pointer font-medium">{{ t('resellerConsole.theme.package.guideTitle') }}</summary>
          <dl class="mt-3 grid gap-x-5 gap-y-2 sm:grid-cols-[auto_1fr]">
            <template v-for="file in PACKAGE_FILES" :key="file.path">
              <dt class="font-mono text-xs leading-5">{{ file.path }}</dt>
              <dd class="text-xs leading-5 text-muted-foreground max-sm:mb-2">{{ t(`resellerConsole.theme.package.files.${file.key}`) }}</dd>
            </template>
          </dl>
          <p class="mt-3 text-xs leading-relaxed text-muted-foreground">{{ t('resellerConsole.theme.package.rules') }}</p>
        </details>
      </Card>

      <div class="grid items-start gap-5 xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <ThemeEditor v-model="draft" v-model:mode="mode" :template="template" />
        <ThemePreview class="xl:sticky xl:top-20" :theme="draft" :base="template" :mode="mode" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CircleAlert, Download, Info, Undo2, Upload } from 'lucide-vue-next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { resellerAPI, type ResellerThemeSnapshotData, type StorefrontThemeData } from '../../api'
import ResellerPageState from '../../components/reseller-console/ResellerPageState.vue'
import ResellerSectionHeader from '../../components/reseller-console/ResellerSectionHeader.vue'
import ResellerStatusBadge, { type ResellerBadgeTone } from '../../components/reseller-console/ResellerStatusBadge.vue'
import ThemeEditor from '../../components/reseller-console/theme/ThemeEditor.vue'
import ThemePresetPicker from '../../components/reseller-console/theme/ThemePresetPicker.vue'
import ThemePreview from '../../components/reseller-console/theme/ThemePreview.vue'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { toast } from '../../composables/useToast'
import { useAppStore } from '../../stores/app'
import { formatResellerConsoleDate } from '../../utils/resellerConsole'
import { isBuiltinThemeBase, normalizeStorefrontTheme, withThemeBase, type BuiltinThemeBase } from '../../utils/storefrontTheme'

const PACKAGE_FILES = [
  { path: 'theme.json', key: 'manifest' },
  { path: 'style.css', key: 'css' },
  { path: 'blocks/home-top.html', key: 'homeTop' },
  { path: 'blocks/home-bottom.html', key: 'homeBottom' },
  { path: 'blocks/footer.html', key: 'footer' },
  { path: 'images/', key: 'images' },
]

const { t } = useI18n()
const appStore = useAppStore()
const { confirm } = useConfirmDialog()

const loading = ref(false)
const busy = ref(false)
const error = ref('')
// 别处已经改过这份风格，需要先载入最新内容
const conflicted = ref(false)
const snapshot = ref<ResellerThemeSnapshotData | null>(null)
const draft = ref<StorefrontThemeData>(normalizeStorefrontTheme(null))
const mode = ref<'light' | 'dark'>('light')
const packageInput = ref<HTMLInputElement | null>(null)

const dirty = computed(() =>
  snapshot.value !== null && JSON.stringify(draft.value) !== JSON.stringify(normalizeStorefrontTheme(snapshot.value.draft)),
)

const status = computed<{ label: string; tone: ResellerBadgeTone }>(() => {
  if (dirty.value) return { label: t('resellerConsole.theme.status.unsaved'), tone: 'warning' }
  if (snapshot.value?.has_unpublished) return { label: t('resellerConsole.theme.status.unpublished'), tone: 'warning' }
  if (snapshot.value?.published) return { label: t('resellerConsole.theme.status.live'), tone: 'success' }
  return { label: t('resellerConsole.theme.status.none'), tone: 'neutral' }
})

const notices = computed(() => [
  { title: t('resellerConsole.theme.notices.removed'), items: snapshot.value?.removed ?? [] },
  { title: t('resellerConsole.theme.notices.ignored'), items: snapshot.value?.ignored ?? [] },
].filter((notice) => notice.items.length > 0))

// 选「跟随主站」时预览主站当前的模板；店铺发布过风格后，主站模板在单独的字段里
const template = computed<BuiltinThemeBase>(() => {
  if (isBuiltinThemeBase(draft.value.base)) return draft.value.base
  const config = appStore.config
  const site = config?.site_storefront_template ?? config?.storefront_template
  return isBuiltinThemeBase(site) ? site : 'classic'
})

// 编辑器每次修改都会替换 draft。等待响应时若有新输入，只更新服务端基线，保留本地编辑。
const accept = async (request: Promise<{ data: { data: ResellerThemeSnapshotData } }>) => {
  const submitted = draft.value
  const { data: { data: next } } = await request
  snapshot.value = next
  if (draft.value !== submitted) return
  draft.value = normalizeStorefrontTheme(next.draft)
}

const syncPreviewMode = () => {
  mode.value = draft.value.color_mode === 'dark' ? 'dark' : 'light'
}

const messageOf = (err: unknown) => (err instanceof Error && err.message ? err.message : t('personalCenter.common.saveFailed'))

const run = async (action: () => Promise<void>) => {
  busy.value = true
  error.value = ''
  conflicted.value = false
  try {
    await action()
  } catch (err) {
    // 后端会说明是哪一行、哪个文件不合规，原样展示
    error.value = messageOf(err)
    conflicted.value = (err as { statusCode?: number }).statusCode === 409
    window.scrollTo({ top: 0, behavior: 'smooth' })
  } finally {
    busy.value = false
  }
}

const load = async () => {
  loading.value = true
  try {
    await accept(resellerAPI.theme())
    syncPreviewMode()
  } catch {
    snapshot.value = null
  } finally {
    loading.value = false
  }
}

const pickBase = (base: string) => {
  const colorMode = draft.value.color_mode
  draft.value = withThemeBase(draft.value, base)
  if (draft.value.color_mode !== colorMode) syncPreviewMode()
}

// 每次修改都带上页面当前这份内容的版本，别处改过时由后端拒绝，不会互相覆盖
const revision = () => snapshot.value?.revision ?? ''

const saveDraft = async () => {
  await accept(resellerAPI.saveThemeDraft(draft.value, revision()))
  if (dirty.value) toast.info(t('resellerConsole.theme.status.unsaved'))
  return !dirty.value
}

const save = () => run(async () => {
  if (await saveDraft()) toast.success(t('resellerConsole.theme.messages.saved'))
})

const publish = () => run(async () => {
  if (dirty.value) {
    if (!(await saveDraft())) return
    // 保存时有内容被过滤：先停下来让代理看过预览，再点一次才发布
    if (snapshot.value?.removed?.length) {
      toast.info(t('resellerConsole.theme.messages.reviewFirst'))
      return
    }
  }
  await accept(resellerAPI.publishTheme(revision()))
  toast.success(t('resellerConsole.theme.messages.published'))
})

const confirmDiscard = () => !dirty.value || confirm({
  title: t('resellerConsole.theme.discard.title'),
  message: t('resellerConsole.theme.discard.message'),
})

const reload = async () => {
  if (!(await confirmDiscard())) return
  await load()
  error.value = ''
  conflicted.value = false
}

const rollback = async () => {
  if (!(await confirmDiscard())) return
  await run(async () => {
    await accept(resellerAPI.rollbackTheme(revision()))
    syncPreviewMode()
    toast.success(t('resellerConsole.theme.messages.rolledBack'))
  })
}

const onPackage = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !(await confirmDiscard())) return
  await run(async () => {
    await accept(resellerAPI.uploadThemePackage(file, revision()))
    syncPreviewMode()
    toast.success(t('resellerConsole.theme.messages.uploaded'))
  })
}

const download = () => run(async () => {
  // 导出的是服务端草稿，先把页面上的修改存进去
  if (dirty.value && !(await saveDraft())) return
  const { data } = await resellerAPI.downloadThemePackage()
  // 业务错误也是 HTTP 200，只是内容为 JSON，不能当成 ZIP 存下来
  if (data.type.includes('json')) throw new Error(JSON.parse(await data.text()).msg)
  const url = URL.createObjectURL(data)
  const link = document.createElement('a')
  link.href = url
  link.download = 'storefront-theme.zip'
  link.click()
  URL.revokeObjectURL(url)
})

const onBeforeUnload = (event: BeforeUnloadEvent) => {
  if (dirty.value) event.preventDefault()
}

onBeforeRouteLeave(confirmDiscard)
onMounted(() => {
  window.addEventListener('beforeunload', onBeforeUnload)
  void load()
})
onUnmounted(() => window.removeEventListener('beforeunload', onBeforeUnload))
</script>
