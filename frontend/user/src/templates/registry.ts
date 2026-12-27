import { useAppStore } from '../stores/app'

/**
 * 店面模板系统（站长全局切换 · 渐进并行迁移）
 *
 * - 当前激活模板优先级：工作台实时预览(?theme_preview=1) > 本地预览覆盖(?template=) > 站点全局配置(storefront_template)
 *   > 上次访问时的模板 > 默认 classic
 * - classic 沿用现有 ../views/*，其余模板落在 ./<name>/*；
 *   独立模板缺页时自动回退 classic，并通过各自 Layout/CSS 令牌统一整站视觉。
 * - market / arcade 只在代理站的「页面风格」里提供，主站后台不可选。
 */

export type StorefrontTemplate = 'classic' | 'vault' | 'atelier' | 'market' | 'arcade'

export const STOREFRONT_TEMPLATES: StorefrontTemplate[] = ['classic', 'vault', 'atelier', 'market', 'arcade']
export const DEFAULT_TEMPLATE: StorefrontTemplate = 'classic'

const OVERRIDE_KEY = 'dj-storefront-template'
// 站点配置是异步拿到的；记住上次生效的模板，配置返回前先按它渲染，避免每次打开都先闪一下 classic 外壳
const REMEMBER_KEY = 'dj-storefront-template-last'

const isTemplate = (value: unknown): value is StorefrontTemplate =>
    typeof value === 'string' && (STOREFRONT_TEMPLATES as string[]).includes(value)

const readOverride = (): StorefrontTemplate | null => {
    try {
        const value = localStorage.getItem(OVERRIDE_KEY)
        return isTemplate(value) ? value : null
    } catch {
        return null
    }
}

const readRemembered = (): StorefrontTemplate | null => {
    try {
        const value = localStorage.getItem(REMEMBER_KEY)
        return isTemplate(value) ? value : null
    } catch {
        return null
    }
}

/**
 * 工作台「页面风格」的实时预览：页面嵌在同源 iframe 里，URL 带 ?theme_preview=1&base=<模板>。
 * 只在当前页面实例内生效，不写 localStorage，避免把预览状态带给店铺访客视角。
 */
let themePreview: { template: StorefrontTemplate } | null = null

export const isThemePreview = (): boolean => themePreview !== null

let rememberedTemplate = typeof window === 'undefined' ? null : readRemembered()

/** 站点配置返回后调用：记住这次生效的模板，供下次打开时在配置返回前使用。 */
export const rememberTemplate = (value: unknown): void => {
    if (themePreview || !isTemplate(value) || value === rememberedTemplate) return
    rememberedTemplate = value
    try {
        localStorage.setItem(REMEMBER_KEY, value)
    } catch {
        /* localStorage 不可用时忽略 */
    }
}

/** 站点配置返回之前，是否已经知道该用哪套模板（预览覆盖或上次访问的记录）。 */
export const hasTemplateHint = (): boolean => themePreview !== null || readOverride() !== null || rememberedTemplate !== null

/**
 * 预览用：URL 带 ?template=vault / ?template=classic 时持久化到 localStorage，
 * ?template=reset 清除覆盖。站长正式切换走站点配置，不依赖此入口。
 * 在 app 挂载前调用一次即可。
 */
export const initTemplateOverride = (): void => {
    if (typeof window === 'undefined') return
    try {
        const query = new URLSearchParams(window.location.search)
        const previewBase = query.get('base')
        if (query.get('theme_preview') === '1' && window.parent !== window) {
            themePreview = { template: isTemplate(previewBase) ? previewBase : DEFAULT_TEMPLATE }
            return
        }
        const param = query.get('template')
        if (param === 'reset') {
            localStorage.removeItem(OVERRIDE_KEY)
        } else if (isTemplate(param)) {
            localStorage.setItem(OVERRIDE_KEY, param)
        }
    } catch {
        /* localStorage 不可用时忽略 */
    }
}

/** 当前激活的店面模板。 */
export const getActiveTemplate = (): StorefrontTemplate => {
    if (themePreview) return themePreview.template
    const override = readOverride()
    if (override) return override
    try {
        const appStore = useAppStore()
        const fromConfig = appStore.config?.storefront_template
        if (isTemplate(fromConfig)) return fromConfig
    } catch {
        /* pinia 尚未就绪时退回默认 */
    }
    return rememberedTemplate ?? DEFAULT_TEMPLATE
}

// 各独立模板页面（按需动态加载）。key 形如 './vault/Home.vue'、'./atelier/Home.vue'
const templateViews = import.meta.glob(['./{vault,atelier,market,arcade}/*.vue', './{vault,atelier}/auth/*.vue'])

type ViewLoader = () => Promise<unknown>

/**
 * 路由 view 解析器：当前模板下若存在同名页面则加载对应模板页，否则回退传入的 classic loader。
 * 用法：`component: templateView('Home', () => import('../views/Home.vue'))`
 */
export const templateView = (name: string, classicLoader: ViewLoader): ViewLoader => {
    return () => (templateViews[`./${getActiveTemplate()}/${name}.vue`] ?? classicLoader)()
}
