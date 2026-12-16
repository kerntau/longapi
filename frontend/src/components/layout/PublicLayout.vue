<template>
  <div class="flex min-h-screen min-h-svh flex-col bg-[#fafaf8] text-neutral-900 dark:bg-[#121212] dark:text-neutral-100">
    <header class="page-width">
      <nav class="flex min-h-16 md:min-h-20 items-center justify-between gap-2">
        <a :href="linkHome ? '/home' : undefined" class="flex min-w-0 items-center gap-2.5">
          <img :src="siteLogo || '/logo.svg'" alt="" class="size-9 shrink-0 object-contain" />
          <span class="truncate text-lg font-semibold tracking-tight">{{ siteName }}</span>
        </a>
        <div class="flex shrink-0 items-center gap-1 sm:gap-3">
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="nav-action"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
            <span class="hidden sm:inline">{{ t('home.docs') }}</span>
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="nav-action"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <LocaleSwitcher />
          <button
            type="button"
            class="nav-action"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="md" />
          </button>
        </div>
      </nav>
    </header>

    <slot />

    <footer class="page-width border-t border-black/10 py-6 text-center text-xs text-neutral-500 [overflow-wrap:anywhere] dark:border-white/10 dark:text-neutral-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  siteLogo: string
  siteName: string
  linkHome?: boolean
  docUrl?: string
  showModelPlazaEntry?: boolean
}>()

const { t } = useI18n()
const isDark = ref(document.documentElement.classList.contains('dark'))
const currentYear = new Date().getFullYear()

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}
</script>

<style scoped>
.page-width {
  width: min(88%, 1160px);
  margin-inline: auto;
}

.nav-action {
  @apply inline-flex h-10 min-w-10 items-center justify-center gap-2 rounded-lg text-sm text-neutral-600 transition-colors hover:bg-black/5 dark:text-neutral-300 dark:hover:bg-white/10;
}
</style>
