<template>
  <div class="arcade-scope">
    <header class="fixed inset-x-0 top-0 z-50 border-b-2 border-primary bg-background">
      <div class="container mx-auto flex h-16 items-center gap-4 px-4 lg:gap-8">
        <StorefrontBrand class="ac-display max-w-[56vw] text-[22px] font-bold lg:max-w-72" />

        <nav class="flex h-full min-w-0 items-stretch max-lg:hidden">
          <component
            :is="item.type === 'route' ? RouterLink : 'a'"
            v-for="item in primaryNavItems"
            :key="item.key"
            v-bind="item.type === 'route'
              ? { to: item.path, exactActiveClass: '!text-foreground !bg-secondary' }
              : { href: item.path, target: item.target, rel: 'noopener noreferrer' }"
            class="flex items-center whitespace-nowrap px-4 text-sm font-semibold text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
          >
            {{ item.label }}
          </component>
        </nav>

        <StorefrontTopbarActions class="ml-auto" />
      </div>
    </header>

    <main class="flex-1 pb-14 lg:pb-0">
      <slot />
    </main>

    <Footer />
    <BackToTop />
    <MobileBottomNav />
  </div>
</template>

<script setup lang="ts">
import { RouterLink } from 'vue-router'
import BackToTop from '../../../components/BackToTop.vue'
import Footer from '../../../components/Footer.vue'
import MobileBottomNav from '../../../components/MobileBottomNav.vue'
import { useNavConfig } from '../../../composables/useNavConfig'
import StorefrontBrand from '../../shared/StorefrontBrand.vue'
import StorefrontTopbarActions from '../../shared/StorefrontTopbarActions.vue'
import { useTemplateTokens } from '../../shared/useTemplateTokens'
import '../../shared/fallback.css'
import '../styles/arcade.css'

const { primaryNavItems } = useNavConfig()
useTemplateTokens('arcade-tokens')
</script>
