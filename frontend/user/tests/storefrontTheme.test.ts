import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  allowsCustomContent,
  buildThemeCss,
  BUILTIN_THEME_BASES,
  contrastRatio,
  normalizeStorefrontTheme,
  readableTextOn,
  TEMPLATE_PALETTES,
  withThemeBase,
  withUploadBase,
} from '../src/utils/storefrontTheme.ts'

test('normalizeStorefrontTheme fills gaps and drops values that could break out of the generated CSS', () => {
  const theme = normalizeStorefrontTheme({
    base: 'market',
    radius: '0}body{display:none',
    font: 'comic',
    light: { accent: '#FF0000', page: 'red;}body{display:none', surface: '#fff' },
    blocks: { home_top: '<p>hi</p>' },
  })
  assert.equal(theme.radius, '')
  assert.equal(theme.font, '')
  assert.deepEqual(theme.light, { accent: '#ff0000', page: '', surface: '', text: '' })
  assert.deepEqual(theme.dark, { accent: '', page: '', surface: '', text: '' })
  assert.deepEqual(theme.blocks, { home_top: '<p>hi</p>', home_bottom: '', footer: '' })
  assert.equal(buildThemeCss(normalizeStorefrontTheme(null)), '')
})

test('buildThemeCss writes template aliases and keeps light and dark palettes apart', () => {
  const css = buildThemeCss(normalizeStorefrontTheme({
    light: { accent: '#ffd23f' },
    dark: { page: '#101010', text: '#eeeeee' },
  }))
  const [light, dark] = css.split('\n') as [string, string]
  assert.match(light, /^:root:not\(#_\):not\(\.dark\),/)
  assert.match(light, /--ui-accent:#ffd23f;--red:#ffd23f;--at-brand:#ffd23f/)
  assert.match(light, /--ui-text-on-accent:#16181d/)
  assert.doesNotMatch(light, /--ui-bg-page/)
  assert.match(dark, /^:root:not\(#_\)\.dark,/)
  assert.match(dark, /--ui-bg-page:#101010;--bg:#101010;--at-bg-page:#101010/)
  assert.match(dark, /--ui-text-primary:#eeeeee/)
})

test('radius and font only emit rules when chosen', () => {
  assert.match(buildThemeCss(normalizeStorefrontTheme({ radius: 'sharp' })), /--ui-radius-lg:4px/)
  assert.match(buildThemeCss(normalizeStorefrontTheme({ radius: 'round' })), /--ac-cut:0px/)
  assert.match(buildThemeCss(normalizeStorefrontTheme({ font: 'serif' })), /font-family:Georgia/)
})

test('accent text color stays readable', () => {
  assert.equal(readableTextOn('#4f46e5'), '#ffffff')
  assert.equal(readableTextOn('#ffd23f'), '#16181d')
  assert.equal(Math.round(contrastRatio('#000000', '#ffffff')), 21)
})

test('custom CSS and blocks never load on sign-in, checkout, payment or account pages', () => {
  assert.equal(allowsCustomContent('home'), true)
  assert.equal(allowsCustomContent('product-detail'), true)
  const router = readFileSync(new URL('../src/router/index.ts', import.meta.url), 'utf8')
  const names = [...router.matchAll(/name: '([^']+)'/g)].map((match) => match[1] as string)
  const sensitive = names.filter((name) => /checkout|payment|user-|personal-center|order|reseller/.test(name))
  assert.ok(sensitive.length > 20)
  for (const name of sensitive) assert.equal(allowsCustomContent(name), false, name)
  assert.equal(allowsCustomContent(undefined), false)
})

test('switching the built-in style only replaces the default color mode', () => {
  const theme = normalizeStorefrontTheme({ base: 'classic', light: { accent: '#ff0000' } })
  const arcade = withThemeBase(theme, 'arcade')
  assert.equal(arcade.color_mode, 'dark')
  assert.equal(arcade.light.accent, '#ff0000')
  assert.equal(withThemeBase(arcade, 'market').color_mode, '')
  assert.equal(withThemeBase({ ...theme, color_mode: 'light' }, 'arcade').color_mode, 'light')
})

test('editor default palettes match the template stylesheets', () => {
  for (const base of BUILTIN_THEME_BASES.filter((name) => name !== 'classic')) {
    const css = readFileSync(new URL(`../src/templates/${base}/styles/${base}.css`, import.meta.url), 'utf8')
    const split = css.indexOf(`.dark .${base}-scope`)
    for (const [mode, source] of [['light', css.slice(0, split)], ['dark', css.slice(split)]] as const) {
      for (const color of Object.values(TEMPLATE_PALETTES[base][mode])) {
        assert.ok(source.includes(color), `${base} ${mode} ${color}`)
      }
    }
  }
})

test('withUploadBase prefixes upload urls only when the API lives on another origin', () => {
  const css = '.a{background:url("/uploads/reseller/a.png")}'
  assert.equal(withUploadBase(css, ''), css)
  assert.equal(withUploadBase(css, 'https://api.test'), '.a{background:url("https://api.test/uploads/reseller/a.png")}')
  assert.equal(
    withUploadBase('<div style="background:url(&quot;/uploads/a.png&quot;)"></div>', 'https://api.test'),
    '<div style="background:url(&quot;https://api.test/uploads/a.png&quot;)"></div>',
  )
})
