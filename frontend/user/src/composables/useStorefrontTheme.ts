import { computed, shallowRef, watch, watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import type { StorefrontThemeData } from '../api/types'
import { useAppStore } from '../stores/app'
import { getActiveTemplate, isThemePreview } from '../templates/registry'
import { allowsCustomContent, buildThemeCss, normalizeStorefrontTheme, withUploadBase } from '../utils/storefrontTheme'
import { previewThemeMode, useTheme, type ThemeMode } from '../utils/theme'

export const THEME_PREVIEW_MESSAGE = 'storefront-theme-preview'
export const THEME_PREVIEW_READY = 'storefront-theme-preview-ready'

export interface ThemePreviewMessage {
  type: typeof THEME_PREVIEW_MESSAGE
  theme: StorefrontThemeData
  mode: ThemeMode
}

// 配置返回前先用上次的配色渲染外壳，避免每次打开都闪一下模板默认色。
// 只记配色、圆角和字体：自定义 CSS 和区块要等路由确定后才判断能不能加载，记了也用不上。
const REMEMBER_KEY = 'dj-storefront-theme-last'
const STYLE_ID = 'storefront-theme'

const readRemembered = (): StorefrontThemeData | null => {
  try {
    const raw = localStorage.getItem(REMEMBER_KEY)
    return raw ? normalizeStorefrontTheme(JSON.parse(raw)) : null
  } catch {
    return null
  }
}

const remember = (theme: StorefrontThemeData | null) => {
  try {
    if (theme) {
      localStorage.setItem(REMEMBER_KEY, JSON.stringify({ ...theme, css: '', blocks: undefined }))
    } else {
      localStorage.removeItem(REMEMBER_KEY)
    }
  } catch {
    /* localStorage 不可用时忽略 */
  }
}

const previewTheme = shallowRef<StorefrontThemeData | null>(null)

/** 预览页启动时调用一次：接收工作台发来的草稿，不经过接口。 */
export const listenForThemePreview = () => {
  if (!isThemePreview()) return
  window.addEventListener('message', (event: MessageEvent<ThemePreviewMessage>) => {
    if (event.source !== window.parent || event.origin !== window.location.origin) return
    if (event.data?.type !== THEME_PREVIEW_MESSAGE) return
    previewTheme.value = normalizeStorefrontTheme(event.data.theme)
    previewThemeMode(event.data.mode)
  })
  window.parent.postMessage({ type: THEME_PREVIEW_READY }, window.location.origin)
}

/** 代理站的页面风格。代理工作台自身不受风格影响。 */
export const useStorefrontTheme = () => {
  const appStore = useAppStore()
  const route = useRoute()
  const remembered = isThemePreview() ? null : readRemembered()

  const theme = computed<StorefrontThemeData | null>(() => {
    if (route.meta.resellerConsole === true) return null
    if (isThemePreview()) return previewTheme.value
    if (!appStore.config) return remembered
    return appStore.config.storefront_theme ? normalizeStorefrontTheme(appStore.config.storefront_theme) : null
  })
  const blocks = computed(() => (allowsCustomContent(route.name) ? theme.value?.blocks : undefined))

  return { theme, blocks }
}

/** 把页面风格写进文档，由 App.vue 调用一次。 */
export const useStorefrontThemeStyles = () => {
  const appStore = useAppStore()
  const route = useRoute()
  const { theme: mode } = useTheme()
  const { theme } = useStorefrontTheme()

  // 放在 body 末尾：模板的样式表是按需插入 head 的，放 head 里会被后加载的盖过
  const style = document.createElement('style')
  style.id = STYLE_ID
  document.body.appendChild(style)

  watchEffect(() => {
    const current = theme.value
    const custom = current && allowsCustomContent(route.name) ? current.css : ''
    style.textContent = current
      ? withUploadBase(`${buildThemeCss(current)}\n${custom}`, import.meta.env.VITE_API_BASE_URL || '')
      : ''
  })

  // 默认模板的主按钮固定用墨色；换过主色后改用主色，market / arcade 复用默认模板页面时同理
  watchEffect(() => {
    const template = getActiveTemplate()
    const recolored = template === 'classic' && !!theme.value?.[mode.value].accent
    document.body.classList.toggle(
      'accent-buttons',
      route.meta.resellerConsole !== true && (recolored || template === 'market' || template === 'arcade'),
    )
  })

  if (!isThemePreview()) {
    watch(() => appStore.config, (config) => {
      if (config) remember(config.storefront_theme ? normalizeStorefrontTheme(config.storefront_theme) : null)
    }, { immediate: true })
  }
}
