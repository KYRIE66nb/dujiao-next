import type { StorefrontThemeData, StorefrontThemePalette } from '../api/types'

/**
 * 代理站页面风格的纯函数部分：默认值、可选项，以及把配色/圆角/字体转成覆盖各模板令牌的 CSS。
 */

export const THEME_COLOR_KEYS = ['accent', 'page', 'surface', 'text'] as const
export const THEME_BLOCK_KEYS = ['home_top', 'home_bottom', 'footer'] as const
export const THEME_RADII = ['', 'sharp', 'soft', 'round'] as const
export const THEME_FONTS = ['', 'system', 'serif', 'rounded', 'mono'] as const
export const THEME_COLOR_MODES = ['', 'light', 'dark', 'system'] as const

/** 五套内置风格，顺序即工作台里的展示顺序。 */
export const BUILTIN_THEME_BASES = ['classic', 'vault', 'atelier', 'market', 'arcade'] as const
export type BuiltinThemeBase = (typeof BUILTIN_THEME_BASES)[number]

export const isBuiltinThemeBase = (value: unknown): value is BuiltinThemeBase =>
  (BUILTIN_THEME_BASES as readonly unknown[]).includes(value)

/** 各模板自带的颜色，用于缩略图、取色器初始值和可读性检查。改模板令牌时这里要一起改。 */
export const TEMPLATE_PALETTES: Record<BuiltinThemeBase, { light: StorefrontThemePalette; dark: StorefrontThemePalette }> = {
  classic: {
    light: { accent: '#1d1d1f', page: '#f5f5f7', surface: '#ffffff', text: '#1d1d1f' },
    dark: { accent: '#f5f5f7', page: '#000000', surface: '#1c1c1e', text: '#f5f5f7' },
  },
  vault: {
    light: { accent: '#4f46e5', page: '#f6f6fb', surface: '#ffffff', text: '#1c1b2e' },
    dark: { accent: '#6366f1', page: '#15151f', surface: '#1f1f2c', text: '#ececf6' },
  },
  atelier: {
    light: { accent: '#4f46e5', page: '#f8fafc', surface: '#ffffff', text: '#0f172a' },
    dark: { accent: '#6366f1', page: '#08090d', surface: '#11131a', text: '#f1f5f9' },
  },
  market: {
    light: { accent: '#d93a00', page: '#f4f4f2', surface: '#ffffff', text: '#1f1f1f' },
    dark: { accent: '#ff7a45', page: '#161412', surface: '#211e1b', text: '#f3efea' },
  },
  arcade: {
    light: { accent: '#0b7a75', page: '#eef3f2', surface: '#ffffff', text: '#0d1f22' },
    dark: { accent: '#ffd23f', page: '#0a1416', surface: '#112024', text: '#eef6f5' },
  },
}

/** 切换内置风格：默认明暗如果还是上一套风格的默认值就跟着换，手动选过的保留。 */
export const withThemeBase = (theme: StorefrontThemeData, base: string): StorefrontThemeData => {
  const defaultMode = (value: string) => (value === 'arcade' ? 'dark' : '')
  return {
    ...theme,
    base,
    color_mode: theme.color_mode === defaultMode(theme.base) ? defaultMode(base) : theme.color_mode,
  }
}

const HEX_COLOR = /^#[0-9a-f]{6}$/i

const emptyPalette = (): StorefrontThemePalette => ({ accent: '', page: '', surface: '', text: '' })

const text = (value: unknown): string => (typeof value === 'string' ? value : '')

const readPalette = (raw: unknown): StorefrontThemePalette => {
  const source = (raw ?? {}) as Record<string, unknown>
  const palette = emptyPalette()
  for (const key of THEME_COLOR_KEYS) {
    const value = text(source[key]).toLowerCase()
    // 颜色会拼进 CSS，格式不对的一律当作未设置
    if (HEX_COLOR.test(value)) palette[key] = value
  }
  return palette
}

const oneOf = (value: unknown, allowed: readonly string[]): string => {
  const candidate = text(value)
  return allowed.includes(candidate) ? candidate : ''
}

/** 补齐缺失字段并丢弃非法取值，返回的对象可以安全地用于生成 CSS。 */
export const normalizeStorefrontTheme = (raw: unknown): StorefrontThemeData => {
  const source = (raw ?? {}) as Record<string, any>
  return {
    base: text(source.base),
    color_mode: oneOf(source.color_mode, THEME_COLOR_MODES),
    radius: oneOf(source.radius, THEME_RADII),
    font: oneOf(source.font, THEME_FONTS),
    light: readPalette(source.light),
    dark: readPalette(source.dark),
    css: text(source.css),
    blocks: {
      home_top: text(source.blocks?.home_top),
      home_bottom: text(source.blocks?.home_bottom),
      footer: text(source.blocks?.footer),
    },
  }
}

/** 允许加载代理自定义 CSS 和区块的页面。登录、结算、支付、订单等页面只跟随配色。 */
const CUSTOM_CONTENT_ROUTES = new Set([
  'home',
  'products',
  'category-products',
  'product-detail',
  'cart',
  'terms',
  'privacy',
  'about',
  'notice',
  'blog',
  'blog-detail',
  'not-found',
])

export const allowsCustomContent = (routeName: unknown): boolean => CUSTOM_CONTENT_ROUTES.has(String(routeName ?? ''))

const luminance = (hex: string): number => {
  const channel = (offset: number) => {
    const value = parseInt(hex.slice(offset, offset + 2), 16) / 255
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5)
}

/** WCAG 对比度，用于挑选主色上的文字颜色和编辑器里的可读性提示。 */
export const contrastRatio = (a: string, b: string): number => {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (high + 0.05) / (low + 0.05)
}

const DARK_INK = '#16181d'

export const readableTextOn = (background: string): string =>
  contrastRatio(background, '#ffffff') >= 3.5 ? '#ffffff' : DARK_INK

/**
 * vault / atelier 的部分样式直接引用自己的变量而不是 --ui-*，需要同步写入。
 * market / arcade 只用 --ui-*，不在此列。
 */
const TEMPLATE_ALIASES: Record<string, string[]> = {
  '--ui-bg-page': ['--bg', '--at-bg-page'],
  '--ui-bg-elevated': ['--surface', '--at-bg-surface'],
  '--ui-bg-soft': ['--surface-2', '--at-bg-subtle'],
  '--ui-bg-muted': ['--bg-warm', '--at-bg-hover'],
  '--ui-bg-overlay': ['--at-bg-nav'],
  '--ui-text-primary': ['--ink', '--at-ink'],
  '--ui-text-secondary': ['--ink-2', '--at-ink-2'],
  '--ui-text-muted': ['--ink-3', '--at-ink-3'],
  '--ui-border': ['--border', '--at-line'],
  '--ui-border-strong': ['--border-strong', '--at-line-strong'],
  '--ui-accent': ['--red', '--at-brand'],
  '--ui-accent-hover': ['--red-strong', '--at-brand-hover'],
  '--ui-accent-soft': ['--red-soft', '--at-brand-soft', '--at-brand-glow', '--at-aurora'],
  '--ui-text-on-accent': ['--on-red'],
}

const mix = (a: string, percent: number, b: string) => `color-mix(in srgb, ${a} ${percent}%, ${b})`

const paletteTokens = (palette: StorefrontThemePalette, dark: boolean): Record<string, string> => {
  const tokens: Record<string, string> = {}
  const surface = palette.surface || 'var(--ui-bg-elevated)'
  const ink = palette.text || 'var(--ui-text-primary)'

  if (palette.page) tokens['--ui-bg-page'] = palette.page
  if (palette.surface) {
    tokens['--ui-bg-elevated'] = palette.surface
    tokens['--ui-bg-overlay'] = mix(palette.surface, 82, 'transparent')
    tokens['--ui-bg-overlay-strong'] = mix(palette.surface, 93, 'transparent')
  }
  if (palette.surface || palette.text) {
    tokens['--ui-bg-soft'] = mix(surface, 94, ink)
    tokens['--ui-bg-muted'] = mix(surface, 90, ink)
  }
  if (palette.text) {
    tokens['--ui-text-primary'] = palette.text
    tokens['--ui-price-primary'] = palette.text
    tokens['--ui-text-secondary'] = mix(palette.text, 82, surface)
    tokens['--ui-text-muted'] = mix(palette.text, 64, surface)
    tokens['--ui-price-original'] = mix(palette.text, 64, surface)
    tokens['--ui-border'] = mix(palette.text, 13, 'transparent')
    tokens['--ui-border-strong'] = mix(palette.text, 24, 'transparent')
  }
  if (palette.accent) {
    tokens['--ui-accent'] = palette.accent
    tokens['--ui-accent-hover'] = mix(palette.accent, 86, dark ? '#ffffff' : '#000000')
    tokens['--ui-accent-soft'] = mix(palette.accent, dark ? 22 : 13, 'transparent')
    tokens['--ui-text-on-accent'] = readableTextOn(palette.accent)
    tokens['--ui-focus-ring'] = mix(palette.accent, 26, 'transparent')
    tokens['--ring'] = `0 0 0 4px ${mix(palette.accent, 22, 'transparent')}`
    tokens['--at-line-hi'] = mix(palette.accent, 44, 'transparent')
  }
  return tokens
}

const declarations = (tokens: Record<string, string>): string =>
  Object.entries(tokens)
    .flatMap(([name, value]) => [name, ...(TEMPLATE_ALIASES[name] ?? [])].map((key) => `${key}:${value}`))
    .join(';')

// :not(#_) 把优先级抬到 ID 级，确保盖过各模板自己的令牌，且不受样式表加载顺序影响
const ROOT = ':root:not(#_)'
const SCOPES = 'body,.vault-scope,.atelier-scope,.market-scope,.arcade-scope'
const DIALOGS = "[role='dialog'],[role='alertdialog']"

const RADIUS_STEPS: Record<string, [string, string, string, string]> = {
  sharp: ['2px', '3px', '4px', '6px'],
  soft: ['8px', '12px', '16px', '20px'],
  round: ['14px', '20px', '26px', '32px'],
}

const radiusCss = (radius: string): string => {
  const steps = RADIUS_STEPS[radius]
  if (!steps) return ''
  const [sm, md, lg, xl] = steps
  const rules = [
    // arcade 的切角与圆角互斥：选了圆角就把切角收平
    `${ROOT},${ROOT} :is(${SCOPES},${DIALOGS},:is(${DIALOGS})>*){--ui-radius-sm:${sm};--ui-radius-md:${md};--ui-radius-lg:${lg};--ui-radius-xl:${xl};--r-sm:${sm};--r:${md};--r-lg:${lg};--r-xl:${xl}${radius === 'sharp' ? '' : ';--ac-cut:0px'}}`,
    `${ROOT} body :is(${DIALOGS}){border-radius:${lg}}`,
  ]
  if (radius === 'round') return rules.join('\n')
  // 默认模板的按钮、搜索框和卡片写死了胶囊与 22/28px，变量管不到，这里单独收
  rules.push(
    `${ROOT} body :is(a,button,input):is(.rounded-full,.theme-pill-link,[data-slot='button']):not([role='switch'],[role='radio'],[type='radio']){--ui-radius-sm:${md};--ui-radius-md:${md};border-radius:${md}}`,
    `${ROOT} body ${radius === 'sharp' ? "[class*='rounded-[']" : "[class*='rounded-[2']"}{border-radius:${lg}}`,
  )
  return rules.join('\n')
}

const THEME_FONT_STACKS: Record<string, string> = {
  system: 'system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif',
  serif: 'Georgia,"Songti SC","Noto Serif SC",SimSun,serif',
  rounded: 'ui-rounded,"SF Pro Rounded","Yuanti SC",YouYuan,"PingFang SC",system-ui,sans-serif',
  mono: 'ui-monospace,"SF Mono",Menlo,Consolas,"PingFang SC","Microsoft YaHei",monospace',
}

const fontCss = (font: string): string => {
  const stack = THEME_FONT_STACKS[font]
  if (!stack) return ''
  return `${ROOT},${ROOT} :is(${SCOPES}){font-family:${stack};--font-head:${stack};--font-body:${stack};--ac-display:${stack}}`
}

/** 生成覆盖模板令牌的 CSS（不含代理自己写的 CSS）。未设置的项不输出，继续用模板默认值。 */
export const buildThemeCss = (theme: StorefrontThemeData): string => {
  const rules: string[] = []
  for (const [mode, palette] of [['light', theme.light], ['dark', theme.dark]] as const) {
    const body = declarations(paletteTokens(palette, mode === 'dark'))
    if (!body) continue
    const root = mode === 'dark' ? `${ROOT}.dark` : `${ROOT}:not(.dark)`
    rules.push(`${root},${root} :is(${SCOPES}){${body}}`)
  }
  rules.push(radiusCss(theme.radius), fontCss(theme.font))
  return rules.filter(Boolean).join('\n')
}

/** 前后端分离部署时图片在 API 域名下，给 CSS 和区块内联样式里的 /uploads/ 地址补上前缀。 */
export const withUploadBase = (content: string, apiBase: string): string =>
  apiBase ? content.replace(/url\((["']|&#34;|&quot;|&#39;)?\/uploads\//g, (match) => match.replace('/uploads/', `${apiBase}/uploads/`)) : content
