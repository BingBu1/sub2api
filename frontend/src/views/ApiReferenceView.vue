<template>
  <div class="tutorial-page api-ref">
    <header class="api-ref-hero">
      <div class="api-ref-container">
        <p class="api-ref-eyebrow">{{ t('tutorials.apiReference.eyebrow') }}</p>
        <h1>{{ t('tutorials.apiReference.title') }}</h1>
        <p class="api-ref-lead">{{ t('tutorials.apiReference.lead') }}</p>
        <div class="api-ref-base">
          <span>{{ t('tutorials.apiReference.baseUrl') }}</span>
          <code>{{ endpoints.api }}</code>
          <button type="button" @click="copyBase">
            <Icon :name="copied ? 'check' : 'copy'" size="sm" />{{ t(copied ? 'tutorials.copied' : 'tutorials.copy') }}
          </button>
        </div>
        <div class="api-ref-actions">
          <RouterLink to="/keys" class="api-ref-primary">{{ t('tutorials.createKey') }}<Icon name="arrowRight" size="sm" /></RouterLink>
          <RouterLink to="/tutorials">{{ t('tutorials.apiReference.tutorials') }}</RouterLink>
          <RouterLink to="/model-plaza">{{ t('tutorials.apiReference.modelPlaza') }}</RouterLink>
        </div>
      </div>
    </header>

    <div class="api-ref-container api-ref-layout">
      <aside class="api-ref-nav">
        <div class="api-ref-search">
          <Icon name="search" size="sm" />
          <input v-model="search" type="search" :aria-label="t('tutorials.apiReference.search')" :placeholder="t('tutorials.apiReference.search')" />
        </div>
        <nav :aria-label="t('tutorials.apiReference.title')">
          <button type="button" class="api-ref-nav-link" @click="jump('auth')">{{ t('tutorials.apiReference.auth') }}</button>
          <div v-for="group in visibleGroups" :key="group.id" class="api-ref-nav-group">
            <p>{{ group.title }}</p>
            <button v-for="ep in group.endpoints" :key="ep.id" type="button" class="api-ref-nav-link" @click="jump(ep.id)">
              <span class="api-method" :class="`is-${ep.method.toLowerCase()}`">{{ ep.method }}</span>
              <span class="api-ref-nav-title">{{ ep.title }}</span>
            </button>
          </div>
          <p v-if="!visibleGroups.length" class="api-ref-empty">{{ t('tutorials.noResults') }}</p>
        </nav>
      </aside>

      <main class="api-ref-main">
        <div class="api-ref-env">
          <span>{{ t('tutorials.commandEnvironment') }}</span>
          <div class="tutorial-segmented" role="group" :aria-label="t('tutorials.commandEnvironment')">
            <button type="button" :aria-pressed="shell === 'powershell'" @click="shell = 'powershell'">Windows PowerShell</button>
            <button type="button" :aria-pressed="shell === 'bash'" @click="shell = 'bash'">macOS / Linux</button>
          </div>
        </div>

        <section id="auth" class="api-ref-section">
          <h2>{{ t('tutorials.apiReference.auth') }}</h2>
          <p>{{ t('tutorials.apiReference.authLead') }}</p>
          <div class="tutorial-table-wrap" tabindex="0" role="region" :aria-label="t('tutorials.apiReference.auth')">
            <table>
              <thead><tr><th scope="col">{{ t('tutorials.apiReference.header') }}</th><th scope="col">{{ t('tutorials.apiReference.usedBy') }}</th></tr></thead>
              <tbody>
                <tr><td><code>Authorization: Bearer &lt;key&gt;</code></td><td>{{ t('tutorials.apiReference.authBearer') }}</td></tr>
                <tr><td><code>x-api-key: &lt;key&gt;</code></td><td>{{ t('tutorials.apiReference.authAnthropic') }}</td></tr>
                <tr><td><code>x-goog-api-key: &lt;key&gt;</code></td><td>{{ t('tutorials.apiReference.authGoogle') }}</td></tr>
              </tbody>
            </table>
          </div>
          <div class="docs-note"><Icon name="infoCircle" size="sm" /><p>{{ t('tutorials.apiReference.authNote') }}</p></div>
          <TutorialCodeBlock :key="examples.key" :label="terminal" :code="examples.key" />
        </section>

        <section v-for="group in visibleGroups" :id="`group-${group.id}`" :key="group.id" class="api-ref-group">
          <h2>{{ group.title }}</h2>
          <p class="api-ref-group-desc">{{ group.description }}</p>
          <article v-for="ep in group.endpoints" :id="ep.id" :key="ep.id" class="api-ref-endpoint">
            <header>
              <h3>{{ ep.title }}</h3>
              <p class="api-ref-path">
                <span class="api-method" :class="`is-${ep.method.toLowerCase()}`">{{ ep.method }}</span><code>{{ ep.path }}</code>
              </p>
            </header>
            <p>{{ ep.description }}</p>
            <ul v-if="ep.related?.length" class="api-ref-related">
              <li v-for="r in ep.related" :key="`${r.method}${r.path}`">
                <span class="api-method" :class="`is-${r.method.toLowerCase()}`">{{ r.method }}</span><code>{{ r.path }}</code><span>{{ r.note }}</span>
              </li>
            </ul>
            <TutorialCodeBlock v-if="ep.example" :key="ep.example" :label="terminal" :code="ep.example" />
            <RouterLink v-if="ep.guide" :to="ep.guide.href" class="api-ref-guide">{{ ep.guide.label }}<Icon name="arrowRight" size="xs" /></RouterLink>
          </article>
        </section>

        <p class="docs-live-note">{{ t('tutorials.liveInfo') }}</p>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import TutorialCodeBlock from '@/components/tutorialDocs/TutorialCodeBlock.vue'
import { tutorialEndpoints, tutorialExamples, type TutorialShell } from '@/components/tutorialDocs/tutorialExamples'
import { apiReference, apiReferenceSearchText } from '@/components/tutorialDocs/apiReference'

const { t, locale } = useI18n()
const appStore = useAppStore()
const shell = ref<TutorialShell>(navigator.userAgent.includes('Windows') ? 'powershell' : 'bash')
const search = ref('')
const copied = ref(false)
let copyTimer: ReturnType<typeof setTimeout> | undefined

const endpoints = computed(() => tutorialEndpoints(appStore.cachedPublicSettings?.api_base_url || appStore.apiBaseUrl || '', window.location.origin))
const examples = computed(() => tutorialExamples(endpoints.value.root, endpoints.value.api, shell.value))
const terminal = computed(() => (shell.value === 'powershell' ? 'PowerShell' : 'Bash / zsh'))
const groups = computed(() => apiReference(locale.value, endpoints.value.root, endpoints.value.api, shell.value))
const visibleGroups = computed(() => {
  const terms = search.value.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean)
  if (!terms.length) return groups.value
  return groups.value
    .map((group) => ({ ...group, endpoints: group.endpoints.filter((ep) => { const text = apiReferenceSearchText(ep); return terms.every((term) => text.includes(term)) }) }))
    .filter((group) => group.endpoints.length)
})

function jump(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
async function copyBase() {
  clearTimeout(copyTimer)
  try {
    await navigator.clipboard.writeText(endpoints.value.api)
    copied.value = true
    copyTimer = setTimeout(() => { copied.value = false }, 1800)
  } catch {
    copied.value = false
  }
}
onMounted(() => { void appStore.fetchPublicSettings() })
onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<style src="@/components/tutorialDocs/tutorial-docs.css"></style>
<style scoped>
.api-ref-container { width: min(100% - 32px, 1200px); margin-inline: auto; }
.api-ref-hero { padding: 40px 0 28px; border-bottom: 1px solid var(--docs-line); background: var(--docs-surface); }
.api-ref-eyebrow { margin: 0 0 6px; color: var(--docs-accent); font-size: 12px; font-weight: 600; letter-spacing: .08em; text-transform: uppercase; }
.api-ref-hero h1 { margin: 0; font-size: clamp(26px, 4vw, 36px); line-height: 1.2; }
.api-ref-lead { max-width: 680px; margin: 10px 0 0; color: var(--docs-muted); line-height: 1.7; }
.api-ref-base { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; width: fit-content; max-width: 100%; margin-top: 20px; padding: 8px 8px 8px 14px; border: 1px solid var(--docs-line); border-radius: 8px; background: var(--docs-bg); }
.api-ref-base > span { color: var(--docs-muted); font-size: 12px; }
.api-ref-base code { overflow-wrap: anywhere; font: 13px/1.6 Consolas, 'SFMono-Regular', monospace; }
.api-ref-base button { display: inline-flex; align-items: center; gap: 4px; padding: 4px 8px; border-radius: 6px; color: var(--docs-accent); font-size: 12px; }
.api-ref-base button:hover { background: var(--docs-selected); }
.api-ref-actions { display: flex; flex-wrap: wrap; gap: 8px 18px; align-items: center; margin-top: 18px; font-size: 14px; }
.api-ref-actions a { color: var(--docs-accent); }
.api-ref-actions .api-ref-primary { display: inline-flex; align-items: center; gap: 6px; padding: 8px 14px; border-radius: 8px; background: var(--docs-accent); color: #fff; font-weight: 600; }
.dark .api-ref-actions .api-ref-primary { color: #0d1a2b; }

.api-ref-layout { display: grid; gap: 32px; padding-block: 28px 64px; }
@media (min-width: 1024px) { .api-ref-layout { grid-template-columns: 15rem minmax(0, 1fr); } }
.api-ref-nav { min-width: 0; }
@media (min-width: 1024px) {
  .api-ref-nav { position: sticky; top: calc(var(--public-header-height, 76px) + 16px); align-self: start; max-height: calc(100svh - var(--public-header-height, 76px) - 32px); overflow-y: auto; }
}
.api-ref-search { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; padding: 7px 10px; border: 1px solid var(--docs-line); border-radius: 8px; color: var(--docs-muted); }
.api-ref-search input { min-width: 0; flex: 1; border: 0; background: transparent; color: var(--docs-ink); font-size: 13px; outline: none; }
.api-ref-nav-group p { margin: 14px 0 4px; padding-inline: 8px; color: var(--docs-muted); font-size: 11px; font-weight: 600; letter-spacing: .04em; text-transform: uppercase; }
.api-ref-nav-link { display: flex; align-items: center; gap: 8px; width: 100%; padding: 6px 8px; border-radius: 6px; text-align: left; font-size: 13px; }
.api-ref-nav-link:hover { background: var(--docs-selected); }
.api-ref-nav-title { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.api-ref-empty { padding: 8px; color: var(--docs-muted); font-size: 13px; }

.api-method { display: inline-block; flex-shrink: 0; min-width: 3.4em; padding: 1px 5px; border-radius: 4px; font: 600 10px/1.6 Consolas, 'SFMono-Regular', monospace; text-align: center; }
.api-method.is-get { background: #e6f4ea; color: #1e7b34; }
.api-method.is-post { background: #e8f0fe; color: #1a56c4; }
.api-method.is-delete { background: #fde8e8; color: #b42318; }
.dark .api-method.is-get { background: #173a24; color: #8be0a4; }
.dark .api-method.is-post { background: #1b3358; color: #9bbdff; }
.dark .api-method.is-delete { background: #4a1d1d; color: #ffaaa3; }

.api-ref-main { min-width: 0; }
.api-ref-env { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; padding-bottom: 16px; border-bottom: 1px solid var(--docs-line); color: var(--docs-muted); font-size: 13px; }
.api-ref-section, .api-ref-group { scroll-margin-top: calc(var(--public-header-height, 76px) + 16px); padding-top: 28px; }
.api-ref-section h2, .api-ref-group h2 { margin: 0 0 8px; font-size: 22px; }
.api-ref-section > p, .api-ref-group-desc { margin: 0 0 12px; color: var(--docs-muted); line-height: 1.7; }
.api-ref-endpoint { scroll-margin-top: calc(var(--public-header-height, 76px) + 16px); margin-top: 16px; padding: 20px; border: 1px solid var(--docs-line); border-radius: 10px; background: var(--docs-bg); }
.api-ref-endpoint h3 { margin: 0; font-size: 17px; }
.api-ref-endpoint > p { margin: 10px 0 0; line-height: 1.7; }
.api-ref-path { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin: 8px 0 0; }
.api-ref-path code, .api-ref-related code { overflow-wrap: anywhere; font: 13px/1.6 Consolas, 'SFMono-Regular', monospace; }
.api-ref-related { display: grid; gap: 6px; margin: 14px 0 0; padding: 12px; border-radius: 8px; background: var(--docs-surface); list-style: none; }
.api-ref-related li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; font-size: 13px; }
.api-ref-related li > span:last-child { color: var(--docs-muted); }
.api-ref-guide { display: inline-flex; align-items: center; gap: 4px; margin-top: 12px; color: var(--docs-accent); font-size: 13px; }
</style>
