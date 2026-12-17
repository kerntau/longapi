<template>
  <PublicLayout v-if="branded" :site-logo="siteLogo" :site-name="siteName" link-home>
    <main class="account-view mx-auto flex w-[90%] max-w-5xl flex-1 flex-col items-center justify-center gap-4 pb-8 md:w-[88%] md:flex-row md:justify-around md:gap-8 md:py-8">
      <div class="flex w-full min-w-0 flex-col items-center text-center md:w-[45%]">
        <BrandMascot :site-logo="siteLogo" with-mask class="w-36 md:w-full md:max-w-[410px]" />
        <p class="mt-2 hidden font-semibold tracking-tight md:block md:text-2xl lg:text-3xl">
          <BrandSlogan />
        </p>
      </div>

      <div class="account-panel w-full max-w-[430px] rounded-3xl border border-black/[0.07] bg-white px-6 py-7 shadow-[0_14px_50px_rgba(0,0,0,0.045)] dark:border-white/10 dark:bg-dark-900 sm:p-9">
        <slot />
        <div v-if="$slots.footer" class="mt-6 text-center text-sm">
          <slot name="footer" />
        </div>
      </div>
    </main>
  </PublicLayout>
  <div v-else class="relative flex min-h-screen items-center justify-center bg-neutral-50 p-4 dark:bg-dark-950">
    <div class="relative z-10 w-full max-w-md">
      <!-- Logo/Brand -->
      <div class="mb-8 text-center">
        <!-- Custom Logo or Default Logo -->
        <template v-if="settingsLoaded">
          <div
            class="mb-4 inline-flex h-16 w-16 items-center justify-center"
          >
            <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
          </div>
          <h1 class="mb-2 text-3xl font-semibold tracking-tight">
            {{ siteName }}
          </h1>
          <p class="text-sm text-gray-500 dark:text-dark-400">
            {{ siteSubtitle }}
          </p>
        </template>
      </div>

      <!-- Card Container -->
      <div class="card-glass rounded-2xl p-8 shadow-glass">
        <slot />
      </div>

      <!-- Footer Links -->
      <div class="mt-6 text-center text-sm">
        <slot name="footer" />
      </div>

      <!-- Copyright -->
      <div class="mt-8 text-center text-xs text-gray-400 dark:text-dark-500">
        &copy; {{ currentYear }} {{ siteName }}. All rights reserved.
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { resolveSiteSubtitle } from '@/utils/branding'
import { sanitizeUrl } from '@/utils/url'
import BrandMascot from './BrandMascot.vue'
import BrandSlogan from './BrandSlogan.vue'
import PublicLayout from './PublicLayout.vue'

defineProps<{ branded?: boolean }>()

const appStore = useAppStore()
const { t } = useI18n()

const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => resolveSiteSubtitle(appStore.cachedPublicSettings?.site_subtitle, t('home.heroSubtitle')))
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)

const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
/* 密码可见性切换会改变 type，使用 autocomplete 同时覆盖登录、注册和确认密码。 */
.account-view:has(input[autocomplete$="-password"]:focus) {
  --mask-opacity: 1;
  --mask-lift: 0%;
}

.account-panel :deep(.input) {
  @apply min-h-12 rounded-xl text-base sm:text-sm;
}

.account-panel :deep(.input:not(.input-error):focus) {
  @apply border-neutral-500 ring-amber-300/30;
}

.account-panel :deep(.btn-primary) {
  @apply min-h-12 rounded-full bg-neutral-900 bg-none text-white shadow-none hover:bg-neutral-700 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-white;
}
</style>
