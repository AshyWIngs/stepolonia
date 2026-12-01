<script setup lang="ts">
import { ref } from 'vue'
import { portalSettingsPages } from '~/utils/admin-site-settings'
import { accessPages, domains, hasSubpages, isPortalTool, portalPages } from './AdminWorkspaceNavigation'
import type { AdminTool, AdminWorkspaceNavigation } from './AdminWorkspaceNavigation'

const props = defineProps<{
  navigation: AdminWorkspaceNavigation
  locked: boolean
  translate: (key: string) => string
  collectionLabel: (entry: { type_key: string, display_name?: string }) => string
}>()
const mobileMenuOpen = defineModel<boolean>('showLabels', { required: true })
const mobileToggle = ref<HTMLButtonElement>()
const {
  activeTool, expandedTool, portalPage, contentCollections, contentOffset, contentSelection, collectionPageError,
  collectionNavigationLoading, registryCreating, registrySelection, enabledCollections, accessSection,
} = props.navigation

function navigationName(tool: AdminTool) {
  return props.translate(tool === 'registry' ? 'admin.workspace_structure' : `admin.${tool}`)
}

function selectDestination(select: () => void) {
  if (props.locked) return
  select()
  if (!props.navigation.leaveDialog.value?.open && mobileToggle.value?.getClientRects().length) {
    if (document.activeElement instanceof HTMLElement && document.activeElement.closest('#admin-nav-sections')) mobileToggle.value.focus()
    mobileMenuOpen.value = false
  }
}

function closeNavigation(event: KeyboardEvent) {
  if (mobileToggle.value?.getClientRects().length) {
    if (!mobileMenuOpen.value) return
    event.stopPropagation()
    mobileMenuOpen.value = false
    mobileToggle.value.focus()
  } else if (expandedTool.value) {
    event.stopPropagation()
    document.getElementById(`admin-nav-button-${expandedTool.value}`)?.focus()
    expandedTool.value = undefined
  }
}
</script>

<template>
  <nav class="admin-navigation" :class="{ 'admin-nav-open-mobile': mobileMenuOpen }" :aria-label="translate('admin.name')" @keydown.esc="closeNavigation">
    <div class="admin-nav-mobile-tools">
      <span>{{ navigationName(activeTool) }}</span>
      <button ref="mobileToggle" type="button" :aria-expanded="mobileMenuOpen" aria-controls="admin-nav-sections" @click="mobileMenuOpen = !mobileMenuOpen">
        <AdminIcon name="menu" />
        <span>{{ translate('admin.navigation_labels') }}</span>
      </button>
    </div>
    <ul id="admin-nav-sections" class="admin-nav-domains">
      <li
        v-for="tool in domains" :key="tool" :class="{ 'admin-nav-open': expandedTool === tool }"
      >
        <button
          :id="`admin-nav-button-${tool}`" type="button" class="admin-nav-parent" :class="{ 'admin-nav-active': activeTool === tool }"
          :aria-current="activeTool === tool && !hasSubpages(tool) ? 'page' : undefined"
          :aria-expanded="hasSubpages(tool) ? expandedTool === tool : undefined"
          :aria-controls="hasSubpages(tool) ? `admin-nav-${tool}` : undefined"
          :aria-disabled="locked || undefined" @click="navigation.selectTool(tool)"
        >
          <AdminIcon :name="tool" />
          <span class="admin-nav-text">{{ navigationName(tool) }}</span>
          <span v-if="hasSubpages(tool)" class="admin-nav-chevron" aria-hidden="true" />
        </button>
        <ul v-if="hasSubpages(tool)" v-show="expandedTool === tool" :id="`admin-nav-${tool}`" class="admin-nav-children">
          <template v-if="isPortalTool(tool)">
            <li v-for="page in portalPages.filter(item => portalSettingsPages[item].section === tool)" :key="page">
              <button
                type="button" :aria-current="activeTool === tool && portalPage === page ? 'page' : undefined"
                :aria-disabled="locked || undefined" @click="selectDestination(() => navigation.selectPortalPage(page))"
              >
                <AdminIcon :name="page" />
                <span class="admin-nav-text">{{ translate(portalSettingsPages[page].label) }}</span>
              </button>
            </li>
          </template>
          <template v-else-if="tool === 'content'">
            <li v-for="entry in contentCollections" :key="entry.type_id">
              <button
                type="button" dir="auto" :aria-current="activeTool === tool && contentSelection === entry.type_key ? 'page' : undefined"
                :aria-disabled="locked || undefined" @click="selectDestination(() => navigation.selectContent(entry.type_key))"
              >
                <AdminIcon name="collection" :icon-svg="entry.icon_svg" />
                <span class="admin-nav-text" dir="auto">{{ collectionLabel(entry) }}</span>
              </button>
            </li>
            <li v-if="contentOffset !== null">
              <button
                type="button" :disabled="collectionNavigationLoading || locked"
                @click="navigation.loadCollectionNavigation('content', contentOffset)"
              >
                <AdminIcon name="more" />
                <span class="admin-nav-text">{{ translate('admin.content_more_collections') }}</span>
              </button>
            </li>
            <li v-if="collectionPageError" class="admin-error" role="alert">{{ translate(collectionPageError) }}</li>
          </template>
          <template v-else-if="tool === 'registry'">
            <li>
              <button
                type="button" :aria-current="activeTool === tool && !registrySelection && !registryCreating ? 'page' : undefined"
                :aria-disabled="locked || undefined" @click="selectDestination(() => navigation.selectRegistry())"
              >
                <AdminIcon name="registry" />
                <span class="admin-nav-text">{{ translate('admin.content_collections') }}</span>
              </button>
            </li>
            <li v-for="entry in enabledCollections" :key="entry.type_id">
              <button
                type="button" dir="auto" :aria-current="activeTool === tool && registrySelection === entry.type_key ? 'page' : undefined"
                :aria-disabled="locked || undefined" @click="selectDestination(() => navigation.selectRegistry(entry.type_key))"
              >
                <AdminIcon name="collection" :icon-svg="entry.icon_svg" />
                <span class="admin-nav-text" dir="auto">{{ collectionLabel(entry) }}</span>
              </button>
            </li>
          </template>
          <template v-else>
            <li v-for="page in accessPages" :key="page">
              <button
                type="button" :aria-current="activeTool === tool && accessSection === page ? 'page' : undefined"
                :aria-disabled="locked || undefined" @click="selectDestination(() => navigation.selectAccessSection(page))"
              >
                <AdminIcon :name="page" />
                <span class="admin-nav-text">{{ translate(`admin.${page}`) }}</span>
              </button>
            </li>
          </template>
        </ul>
      </li>
    </ul>
  </nav>
</template>

<style scoped>
.admin-navigation {
  min-width: 0;
  padding: 1.65rem clamp(.5rem, 1.3vw, 1.4rem);
  background: var(--admin-bg);
}

.admin-nav-domains, .admin-nav-children {
  display: grid;
  gap: .28rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.admin-nav-domains > li { min-inline-size: 0; }

.admin-nav-children {
  margin-block: .25rem .5rem;
  margin-inline-start: 1rem;
  padding-inline-start: .5rem;
  border-inline-start: 1px solid var(--admin-divider);
}

.admin-navigation button {
  display: flex;
  align-items: center;
  gap: .5rem;
  inline-size: 100%;
  text-align: start;
}

.admin-nav-text { flex: 1; min-inline-size: 0; overflow-wrap: anywhere; }

.admin-nav-mobile-tools { display: none; }
.admin-nav-children button { font-weight: 500; }
.admin-navigation .admin-nav-active:not([aria-current]) { color: var(--admin-action); }
.admin-nav-parent { line-height: 1.35; }
.admin-nav-children button { font-size: .92rem; }

.admin-nav-chevron {
  flex: 0 0 .45rem;
  block-size: .45rem;
  margin-inline-end: .2rem;
  border-inline-end: 2px solid currentColor;
  border-block-end: 2px solid currentColor;
  transform: rotate(45deg);
}

[aria-expanded="true"] > .admin-nav-chevron { transform: rotate(225deg); }

.admin-navigation [aria-current] {
  background: var(--admin-card);
  color: var(--admin-action);
  position: relative;
  font-weight: 700;
}

.admin-navigation [aria-current]::before {
  content: '';
  position: absolute;
  inset-inline-start: 0;
  inset-block: .4rem;
  width: 3px;
  border-radius: 2px;
  background: var(--admin-action);
}

.admin-navigation button[aria-disabled="true"] {
  opacity: .65;
  cursor: default;
}

@media (max-width: 40rem) {
  .admin-navigation { padding: .15rem .6rem; border-block-end: 1px solid var(--admin-divider); }
  .admin-nav-mobile-tools {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: .5rem;
    padding-inline: .5rem;
  }

  .admin-nav-mobile-tools > span { flex: 1 1 8rem; min-inline-size: 0; overflow-wrap: anywhere; }
  .admin-nav-mobile-tools button { flex: none; inline-size: auto; max-inline-size: 100%; }
  .admin-nav-domains { grid-template-columns: minmax(0, 1fr); }
  .admin-navigation:not(.admin-nav-open-mobile) .admin-nav-domains { display: none; }
}

@media (max-width: 24rem) {
  .admin-nav-domains, .admin-nav-children { grid-template-columns: minmax(0, 1fr); }
}

@media (width > 40rem) {
  .admin-navigation { position: sticky; inset-block-start: 0; max-block-size: 100dvh; box-sizing: border-box; overflow: auto; }
}
</style>
