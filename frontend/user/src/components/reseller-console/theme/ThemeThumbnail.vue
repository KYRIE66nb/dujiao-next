<template>
  <!-- 各风格首页的示意图，颜色取自模板默认值 -->
  <svg viewBox="0 0 160 100" class="block w-full" aria-hidden="true">
    <rect width="160" height="100" :fill="c.page" />

    <template v-if="base === 'classic'">
      <rect width="160" height="12" :fill="c.surface" />
      <rect x="8" y="4" width="22" height="4" rx="2" :fill="c.text" />
      <rect x="8" y="18" width="30" height="74" rx="6" :fill="c.surface" />
      <rect x="11" y="22" width="24" height="7" rx="3.5" :fill="c.accent" />
      <rect v-for="i in 4" :key="i" x="14" :y="26 + i * 9" width="16" height="3" rx="1.5" :fill="c.text" opacity=".3" />
      <g v-for="i in 6" :key="`card-${i}`" :transform="`translate(${43 + ((i - 1) % 3) * 38} ${18 + Math.floor((i - 1) / 3) * 38})`">
        <rect width="34" height="35" rx="6" :fill="c.surface" />
        <rect x="3" y="3" width="28" height="16" rx="4" :fill="c.text" opacity=".09" />
        <rect x="4" y="23" width="18" height="2.5" rx="1" :fill="c.text" opacity=".5" />
        <circle cx="28" cy="29" r="3" :fill="c.accent" />
      </g>
    </template>

    <template v-else-if="base === 'vault'">
      <rect x="8" y="5" width="20" height="4" rx="2" :fill="c.text" />
      <rect x="128" y="3" width="24" height="8" rx="4" :fill="c.accent" />
      <rect x="8" y="17" width="144" height="30" rx="7" :fill="c.accent" />
      <rect x="16" y="24" width="54" height="5" rx="2" :fill="c.surface" />
      <rect x="16" y="34" width="26" height="6" rx="3" fill="#f59e0b" />
      <g v-for="i in 4" :key="i" :transform="`translate(${8 + (i - 1) * 37} 54)`">
        <rect width="33" height="38" rx="6" :fill="c.surface" />
        <rect width="33" height="19" rx="6" :fill="c.accent" opacity=".16" />
        <rect x="4" y="24" width="18" height="2.5" rx="1" :fill="c.text" opacity=".5" />
        <rect x="4" y="30" width="11" height="3.5" rx="1" :fill="c.accent" />
      </g>
    </template>

    <template v-else-if="base === 'atelier'">
      <circle v-for="i in 45" :key="i" :cx="6 + ((i - 1) % 15) * 10.6" :cy="22 + Math.floor((i - 1) / 15) * 30" r=".6" :fill="c.text" opacity=".25" />
      <rect x="18" y="5" width="124" height="11" rx="5.5" :fill="c.surface" :stroke="c.text" stroke-opacity=".15" />
      <rect x="25" y="9" width="16" height="3" rx="1.5" :fill="c.text" />
      <rect x="117" y="7" width="20" height="7" rx="3.5" :fill="c.accent" />
      <rect x="30" y="24" width="100" height="10" rx="4" :fill="c.surface" :stroke="c.accent" stroke-opacity=".5" />
      <g v-for="i in 4" :key="`card-${i}`" :transform="`translate(${8 + (i - 1) * 37} 42)`">
        <rect width="33" height="50" rx="4" :fill="c.surface" :stroke="c.text" stroke-opacity=".14" />
        <rect x="4" y="4" width="25" height="20" rx="2" :fill="c.accent" opacity=".12" />
        <rect x="4" y="30" width="18" height="2.5" rx="1" :fill="c.text" opacity=".5" />
        <rect x="4" y="41" width="25" height="5" rx="2" :fill="c.accent" />
      </g>
    </template>

    <template v-else-if="base === 'market'">
      <rect width="160" height="13" :fill="c.surface" />
      <rect x="8" y="4.5" width="18" height="4" :fill="c.text" />
      <rect x="60" y="3" width="56" height="7" :fill="c.page" />
      <rect x="116" y="3" width="14" height="7" :fill="c.accent" />
      <rect x="8" y="18" width="30" height="76" rx="2" :fill="c.surface" />
      <rect x="8" y="21" width="30" height="7" :fill="c.accent" opacity=".14" />
      <rect v-for="i in 7" :key="i" x="12" :y="14.5 + i * 9" :width="i % 2 ? 16 : 12" height="2.5" :fill="i === 1 ? c.accent : c.text" :opacity="i === 1 ? 1 : .35" />
      <g v-for="i in 12" :key="`row-${i}`" :transform="`translate(${43 + ((i - 1) % 2) * 55} ${18 + Math.floor((i - 1) / 2) * 12.8})`">
        <rect width="54" height="12" :fill="c.surface" />
        <rect x="2" y="2" width="8" height="8" :fill="c.text" opacity=".14" />
        <rect x="13" y="4.5" width="18" height="2.5" :fill="c.text" opacity=".5" />
        <rect x="43" y="3.5" width="9" height="5" :fill="c.accent" />
      </g>
    </template>

    <template v-else>
      <rect x="8" y="4" width="22" height="5" :fill="c.text" />
      <rect y="13" width="160" height="1.4" :fill="c.accent" />
      <rect x="8" y="20" width="44" height="7" :fill="c.text" />
      <path v-for="i in 4" :key="i" :transform="`translate(${8 + (i - 1) * 25} 32)`" d="M0 0h19l3 3v5H3L0 5z" :fill="i === 1 ? c.accent : c.surface" />
      <g v-for="i in 4" :key="`card-${i}`" :transform="`translate(${8 + (i - 1) * 37} 46)`">
        <path d="M0 0h27l6 6v42H6l-6-6z" :fill="c.surface" />
        <path d="M0 0h27l6 6v18H0z" :fill="c.text" opacity=".14" />
        <rect x="4" y="29" width="20" height="2.5" :fill="c.text" opacity=".6" />
        <path d="M17 37h10l2 2v5H19l-2-2z" :fill="c.accent" />
      </g>
    </template>
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { TEMPLATE_PALETTES, type BuiltinThemeBase } from '../../../utils/storefrontTheme'

const props = defineProps<{ base: BuiltinThemeBase }>()

const c = computed(() => TEMPLATE_PALETTES[props.base][props.base === 'arcade' ? 'dark' : 'light'])
</script>
