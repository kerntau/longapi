<template>
  <div v-if="hasHomeContent" class="min-h-screen">
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      :title="siteName"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <div v-else v-html="homeContent"></div>
  </div>

  <PublicLayout
    v-else
    :data-testid="compactHomeEnabled ? 'compact-home' : undefined"
    :site-name="siteName"
    :site-logo="siteLogo"
    :doc-url="docUrl"
    :show-model-plaza-entry="showModelPlazaEntry"
  >
    <main
      class="mx-auto flex w-[88%] max-w-[1160px] flex-1 flex-col-reverse items-center justify-center gap-6 py-10 text-center"
      :class="{ 'md:flex-row md:justify-between md:text-left': !compactHomeEnabled }"
    >
      <div class="min-w-0 [overflow-wrap:anywhere]" :class="compactHomeEnabled ? 'max-w-2xl' : 'md:w-[54%]'">
        <h1 v-if="compactHomeEnabled" class="text-4xl font-semibold tracking-tight">{{ siteName }}</h1>
        <h1 v-else class="headline"><BrandSlogan stacked /></h1>
        <p class="mt-5 whitespace-pre-wrap text-base leading-relaxed text-neutral-600 dark:text-neutral-400 md:text-lg">{{ siteSubtitle }}</p>
        <router-link
          :to="destination"
          class="group mt-8 inline-flex min-h-12 items-center gap-5 rounded-full bg-neutral-900 px-6 text-sm font-medium text-white transition-colors hover:bg-neutral-700 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-white"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
          <Icon name="arrowRight" size="md" class="motion-safe:transition-transform motion-safe:group-hover:translate-x-1" />
        </router-link>
      </div>

      <BrandMascot v-if="!compactHomeEnabled" :site-logo="siteLogo" class="w-[min(74%,32svh)] md:w-[43%]" />
    </main>
  </PublicLayout>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import PublicLayout from '@/components/layout/PublicLayout.vue'
import BrandMascot from '@/components/layout/BrandMascot.vue'
import BrandSlogan from '@/components/layout/BrandSlogan.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { resolveSiteSubtitle } from '@/utils/branding'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => resolveSiteSubtitle(appStore.cachedPublicSettings?.site_subtitle, t('home.heroSubtitle')))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const destination = computed(() => isAuthenticated.value ? dashboardPath.value : '/login')

onMounted(() => {
  authStore.checkAuth()

  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.headline {
  font-size: clamp(2rem, 10vw, 3.25rem);
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1.24;
}

@media (min-width: 768px) {
  .headline {
    font-size: clamp(2.75rem, 6vw, 5rem);
  }
}
</style>
