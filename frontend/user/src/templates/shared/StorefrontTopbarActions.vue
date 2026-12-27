<template>
  <div class="flex shrink-0 items-center gap-1">
    <router-link v-if="!userAuthStore.isAuthenticated" to="/guest/orders" :class="[actionClass, 'max-xl:hidden']">
      <ClipboardList class="h-4 w-4 shrink-0" aria-hidden="true" />
      {{ t('navbar.guestOrders') }}
    </router-link>

    <button type="button" :class="iconClass" :aria-label="t('resellerConsole.common.toggleTheme')" @click="toggleTheme">
      <Sun v-if="theme === 'dark'" class="h-[18px] w-[18px]" aria-hidden="true" />
      <Moon v-else class="h-[18px] w-[18px]" aria-hidden="true" />
    </button>

    <router-link to="/cart" class="max-lg:hidden" :class="iconClass" :aria-label="t('navbar.cart')">
      <ShoppingCart class="h-[18px] w-[18px]" aria-hidden="true" />
      <span
        v-if="cartStore.totalItems > 0"
        class="absolute right-0 top-0 grid h-[18px] min-w-[18px] place-items-center rounded-full bg-primary px-1 text-[11px] font-bold leading-none tabular-nums text-primary-foreground"
      >
        {{ cartStore.totalItems > 99 ? '99+' : cartStore.totalItems }}
      </span>
    </router-link>

    <Popover v-model:open="menuOpen">
      <PopoverTrigger as-child>
        <button type="button" :class="iconClass" :aria-label="t('navbar.more')">
          <Menu class="h-[18px] w-[18px]" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" class="w-60 p-1.5">
        <div class="flex flex-col lg:hidden">
          <component
            :is="item.type === 'route' ? RouterLink : 'a'"
            v-for="item in primaryNavItems"
            :key="item.key"
            v-bind="item.type === 'route' ? { to: item.path } : { href: item.path, target: item.target, rel: 'noopener noreferrer' }"
            :class="menuItemClass"
            @click="menuOpen = false"
          >
            <component :is="item.icon" class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="truncate">{{ item.label }}</span>
          </component>
        </div>
        <router-link v-if="!userAuthStore.isAuthenticated" to="/guest/orders" :class="[menuItemClass, 'xl:hidden']" @click="menuOpen = false">
          <ClipboardList class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          {{ t('navbar.guestOrders') }}
        </router-link>
        <button v-else type="button" :class="[menuItemClass, 'text-danger']" @click="logout">
          <LogOut class="h-4 w-4 shrink-0" aria-hidden="true" />
          {{ t('navbar.logout') }}
        </button>
        <p class="mt-1 border-t px-3 pb-1 pt-2.5 text-xs text-muted-foreground">{{ t('navbar.selectLanguage') }}</p>
        <button
          v-for="language in LANGUAGES"
          :key="language.code"
          type="button"
          :class="menuItemClass"
          :aria-pressed="appStore.locale === language.code"
          @click="changeLanguage(language.code)"
        >
          <span class="flex-1 text-left" :class="appStore.locale === language.code && 'font-semibold'">{{ language.name }}</span>
          <Check v-if="appStore.locale === language.code" class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
        </button>
      </PopoverContent>
    </Popover>

    <router-link
      :to="userAuthStore.isAuthenticated ? '/me' : '/auth/login'"
      class="ml-1 inline-flex h-9 items-center gap-1.5 rounded-lg bg-primary px-3.5 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary max-lg:hidden"
    >
      <User class="h-4 w-4 shrink-0" aria-hidden="true" />
      {{ userAuthStore.isAuthenticated ? t('navbar.personalCenter') : t('navbar.login') }}
    </router-link>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, ClipboardList, LogOut, Menu, Moon, ShoppingCart, Sun, User } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useNavConfig } from '../../composables/useNavConfig'
import { useAppStore } from '../../stores/app'
import { useCartStore } from '../../stores/cart'
import { useUserAuthStore } from '../../stores/userAuth'
import { useTheme } from '../../utils/theme'

const LANGUAGES = [
  { code: 'zh-CN', name: '简体中文' },
  { code: 'zh-TW', name: '繁體中文' },
  { code: 'en-US', name: 'English' },
]

const actionClass =
  'inline-flex h-9 items-center gap-1.5 whitespace-nowrap rounded-lg px-3 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary'
const iconClass =
  'relative inline-grid h-10 w-10 shrink-0 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary'
const menuItemClass =
  'flex h-10 w-full items-center gap-2.5 rounded-lg px-3 text-sm font-medium transition-colors hover:bg-secondary focus-visible:outline-2 focus-visible:outline-primary'

const { t } = useI18n()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { theme, toggleTheme } = useTheme()
const { primaryNavItems } = useNavConfig()

const menuOpen = ref(false)

const changeLanguage = (code: string) => {
  appStore.setLocale(code)
  menuOpen.value = false
}

const logout = () => {
  menuOpen.value = false
  userAuthStore.logout()
}
</script>
