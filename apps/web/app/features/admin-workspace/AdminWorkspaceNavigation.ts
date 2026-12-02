import type { useRouter } from '#imports'
import { computed, ref } from 'vue'
import type { LocationQuery, LocationQueryRaw } from 'vue-router'
import { listCollections, listRegistryRenderers, portalHomeTypeKey, readPortalHomeItem, type CollectionChoice, type RegistryCollection } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'
import { portalSettingsPages, type PortalSettingsPage } from '~/utils/admin-site-settings'

export const domains = ['content', 'registry', 'settings', 'localization', 'access'] as const
export const accessPages = ['users', 'roles', 'audit', 'security', 'rate_limits'] as const
export const portalPages = Object.keys(portalSettingsPages) as PortalSettingsPage[]
export type AdminTool = typeof domains[number] | 'account' | 'signed_in'
type AccessPage = typeof accessPages[number]
const createCollectionView = 'new-collection'
const draftIDPattern = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/iu

function sameWorkspace(first: LocationQuery, second: LocationQueryRaw) {
  return first.section === second.section && first.view === second.view &&
    first.group === second.group && first.draft === second.draft
}

function collectionFromView(view: LocationQuery['view'] | undefined) {
  return typeof view === 'string' && view.length <= 128 ? view : ''
}

export function isPortalTool(tool: AdminTool): tool is 'settings' | 'localization' {
  return tool === 'settings' || tool === 'localization'
}

export function hasSubpages(tool: AdminTool) {
  return isPortalTool(tool) || tool === 'access' || tool === 'content' || tool === 'registry'
}

export class AdminWorkspaceNavigation {
  readonly activeTool = ref<AdminTool>('signed_in')
  readonly expandedTool = ref<AdminTool>()
  readonly contentCollections = ref<CollectionChoice[]>([])
  readonly contentOffset = ref<number | null>(null)
  readonly contentSelection = ref('')
  readonly contentDraft = ref('')
  readonly selectedContent = computed(() => this.contentCollections.value.find(entry => entry.type_key === this.contentSelection.value))
  readonly registry = ref<Awaited<ReturnType<typeof listRegistryRenderers>>>()
  readonly registrySelection = ref('')
  readonly registryCreating = ref(false)
  readonly registryForm = ref(0)
  readonly registryShortcuts = computed(() => {
    const entries = this.registry.value?.collections.filter(entry => entry.enabled) ?? []
    if (entries.length <= 8) return entries
    return entries.filter(entry => entry.type_key === this.registrySelection.value)
  })
  readonly collectionNavigationLoading = ref(false)
  readonly collectionNavigationError = ref('')
  readonly collectionPageError = ref('')
  readonly returningToDraftList = ref(false)
  readonly noCollectionsOnEntry = ref(false)
  private collectionNavigationRequest = 0
  private contentSelectionRequest = 0
  private openingDefault = false
  readonly portalPage = ref<PortalSettingsPage>('identity')
  readonly permissionTexts = ref(false)
  readonly accessSection = ref<AccessPage>('users')
  readonly editingState = ref({ dirty: false, busy: false })
  readonly leaveDialog = ref<HTMLDialogElement>()
  private leaveAction: (() => void) | undefined
  private finishHistoryNavigation: ((approved: boolean) => void) | undefined

  constructor(
    private readonly router: ReturnType<typeof useRouter>,
    private readonly isActive: () => boolean,
    private readonly locked: () => boolean,
    private readonly focusHeading: () => Promise<void>,
    private readonly clearFeedback: () => void,
    private readonly notifyRegistryDisabled: () => void,
    private readonly sessionChanged: () => Promise<void>,
  ) {}

  resetWorkspace() {
    this.activeTool.value = 'signed_in'
    this.expandedTool.value = undefined
    this.editingState.value = { dirty: false, busy: false }
  }

  clearLeaveAction = () => {
    if (this.leaveDialog.value?.open) return
    this.leaveAction = undefined
    this.resolveHistoryNavigation(false)
  }

  resetSession() {
    this.returningToDraftList.value = false
    this.leaveAction = undefined
    this.resolveHistoryNavigation(false)
    ++this.collectionNavigationRequest
    this.collectionNavigationLoading.value = false
    this.collectionNavigationError.value = ''
    this.collectionPageError.value = ''
    this.noCollectionsOnEntry.value = false
    this.openingDefault = false
    this.registry.value = undefined
    this.registrySelection.value = ''
    this.registryCreating.value = false
    this.contentSelection.value = ''
    this.contentDraft.value = ''
    this.contentCollections.value = []
    this.contentOffset.value = null
  }

  navigate = (action: () => void) => {
    if (this.locked()) return
    if (!this.editingState.value.dirty) {
      action()
      return
    }
    this.leaveAction = action
    this.leaveDialog.value?.showModal()
  }

  completeNavigation = () => {
    const action = this.leaveAction
    this.leaveAction = undefined
    this.leaveDialog.value?.close()
    this.resolveHistoryNavigation(true)
    action?.()
  }

  private resolveHistoryNavigation(approved: boolean) {
    const finish = this.finishHistoryNavigation
    this.finishHistoryNavigation = undefined
    finish?.(approved)
  }

  observeHistory(isWorkspaceOpen: () => boolean) {
    const adminPath = this.router.currentRoute.value.path
    const removeGuard = this.router.beforeEach((to, from) => {
      if (!isWorkspaceOpen() || from.path !== adminPath) return true
      if (to.path === adminPath) {
        if (sameWorkspace(to.query, from.query) || sameWorkspace(to.query, this.workspaceQuery())) return true
        if (isPortalTool(this.activeTool.value) && (to.query.section === 'settings' || to.query.section === 'localization')) {
          return !this.locked()
        }
      }
      if (this.locked()) return false
      if (!this.editingState.value.dirty) return true
      const dialog = this.leaveDialog.value
      if (!dialog || (dialog.open && !this.finishHistoryNavigation)) return false
      this.resolveHistoryNavigation(false)
      return new Promise<boolean>((resolve) => {
        this.finishHistoryNavigation = resolve
        if (!dialog.open) dialog.showModal()
      })
    })

    const removeObserver = this.router.afterEach((to, _from, failure) => {
      this.returningToDraftList.value = false
      if (failure || to.path !== adminPath || !isWorkspaceOpen() || sameWorkspace(to.query, this.workspaceQuery())) return
      this.restoreWorkspace(to.query, true)
    })

    return () => {
      removeGuard()
      removeObserver()
      this.resolveHistoryNavigation(false)
    }
  }

  private workspaceView(tool: AdminTool) {
    if (isPortalTool(tool)) return this.portalPage.value
    if (tool === 'access') return this.accessSection.value
    if (tool === 'content') return this.contentSelection.value || undefined
    if (tool === 'registry') return this.registryCreating.value ? createCollectionView : this.registrySelection.value || undefined
    return undefined
  }

  private workspaceQuery(): LocationQueryRaw {
    const section = this.activeTool.value === 'signed_in' ? undefined : this.activeTool.value
    const view = this.workspaceView(this.activeTool.value)
    const group = view === 'translations' && section === 'localization' && this.permissionTexts.value ? 'permissions' : undefined
    const draft = section === 'content' && view ? this.contentDraft.value || undefined : undefined
    return { section, view, group, draft }
  }

  async clearWorkspaceLocation() {
    const route = this.router.currentRoute.value
    if (sameWorkspace(route.query, {})) return
    await this.router.replace({ query: { ...route.query, section: undefined, view: undefined, group: undefined, draft: undefined }, hash: route.hash })
  }

  private rememberWorkspace(mode: 'push' | 'replace') {
    const route = this.router.currentRoute.value
    const query = this.workspaceQuery()
    if (sameWorkspace(route.query, query)) return
    void this.router[mode]({ query: { ...route.query, ...query }, hash: route.hash })
  }

  restoreWorkspace(query = this.router.currentRoute.value.query, fromHistory = false) {
    const { section, view, draft } = query
    const tool = section === 'account' ? section : domains.find(entry => entry === section)
    if (tool && isPortalTool(tool)) {
      this.restorePortal(tool, query, fromHistory)
      return
    }
    this.editingState.value = { dirty: false, busy: false }
    this.permissionTexts.value = false
    if (!tool) {
      this.contentDraft.value = ''
      this.openTool('content', false, 'default')
      return
    }
    if (tool === 'access') this.accessSection.value = accessPages.find(page => page === view) ?? 'users'
    if (tool === 'content' && this.restoreContent(collectionFromView(view), draft)) return
    if (tool === 'registry') this.restoreRegistry(view)
    this.openTool(tool, fromHistory, 'replace')
  }

  private restorePortal(tool: 'settings' | 'localization', { view, group }: LocationQuery, fromHistory: boolean) {
    if (!isPortalTool(this.activeTool.value)) {
      this.editingState.value = { dirty: false, busy: false }
      this.permissionTexts.value = false
    }
    if (tool === 'localization' && view === 'translations') this.permissionTexts.value = group === 'permissions'
    const page = portalPages.find(entry => entry === view && portalSettingsPages[entry].section === tool)
    this.openPortalPage(page ?? (tool === 'settings' ? 'identity' : 'languages'), fromHistory, 'replace')
  }

  private restoreRegistry(view: LocationQuery['view'] | undefined) {
    this.registryCreating.value = view === createCollectionView
    this.registrySelection.value = this.registryCreating.value ? '' : collectionFromView(view)
    if (this.activeTool.value === 'registry') ++this.registryForm.value
  }

  private restoreContent(collection: string, draft: LocationQuery['draft'] | undefined) {
    const keepWorkspace = this.activeTool.value === 'content' && this.selectedContent.value?.type_key === collection
    this.contentSelection.value = collection
    this.contentDraft.value = collection && typeof draft === 'string' && draftIDPattern.test(draft) ? draft.toLowerCase() : ''
    if (keepWorkspace) this.rememberWorkspace('replace')
    return keepWorkspace
  }

  private openTool(tool: AdminTool, moveFocus = true, mode: 'push' | 'replace' | 'default' = 'push') {
    this.openingDefault = mode === 'default'
    this.noCollectionsOnEntry.value = false
    if (!isPortalTool(tool)) this.permissionTexts.value = false
    this.activeTool.value = tool
    this.expandedTool.value = hasSubpages(tool) ? tool : undefined
    this.clearFeedback()
    if (tool === 'content') {
      this.contentCollections.value = []
      this.contentOffset.value = null
      void this.loadCollectionNavigation(tool)
    }
    if (tool === 'registry') {
      this.registry.value = undefined
      void this.loadCollectionNavigation(tool)
    }
    if (mode !== 'default') this.rememberWorkspace(mode)
    if (moveFocus) void this.focusHeading()
  }

  openPortalPage = (page: PortalSettingsPage, moveFocus = true, mode: 'push' | 'replace' = 'push') => {
    this.portalPage.value = page
    this.openTool(portalSettingsPages[page].section, moveFocus, mode)
  }

  private activateTool(tool: AdminTool) {
    if (tool === 'content') this.contentDraft.value = ''
    if (isPortalTool(tool)) this.openPortalPage(tool === 'settings' ? 'identity' : 'languages', false)
    else this.openTool(tool, !hasSubpages(tool))
  }

  selectTool = (tool: AdminTool) => {
    if (this.locked()) return
    if (tool === this.activeTool.value) {
      if (hasSubpages(tool)) this.expandedTool.value = this.expandedTool.value === tool ? undefined : tool
      return
    }
    if (isPortalTool(tool) && isPortalTool(this.activeTool.value)) {
      this.activateTool(tool)
      return
    }
    this.navigate(() => {
      this.editingState.value = { dirty: false, busy: false }
      this.activateTool(tool)
    })
  }

  selectPortalPage = (page: PortalSettingsPage) => {
    if (this.locked()) return
    this.openPortalPage(page)
  }

  updatePermissionTexts = (enabled: boolean) => {
    this.permissionTexts.value = enabled
    this.rememberWorkspace('replace')
  }

  openPermissionTexts = () => {
    this.navigate(() => {
      this.editingState.value = { dirty: false, busy: false }
      this.permissionTexts.value = true
      this.openPortalPage('translations')
    })
  }

  selectAccessSection = (section: AccessPage) => {
    if (section === this.accessSection.value) return
    this.navigate(() => {
      this.editingState.value = { dirty: false, busy: false }
      this.accessSection.value = section
      this.rememberWorkspace('push')
      void this.focusHeading()
    })
  }

  private currentCollectionRequest(tool: 'content' | 'registry', request: number) {
    return this.isActive() && request === this.collectionNavigationRequest && this.activeTool.value === tool
  }

  private async updateContentMenu(offset: number, request: number, seek = !offset && Boolean(this.contentSelection.value)): Promise<void> {
    const page = await listCollections(offset)
    if (!this.currentCollectionRequest('content', request)) return
    this.contentCollections.value = offset ? [...this.contentCollections.value, ...page.items] : page.items
    this.contentOffset.value = page.next_offset
    if (seek && !this.selectedContent.value && page.next_offset !== null && page.next_offset > offset) {
      return this.updateContentMenu(page.next_offset, request, true)
    }
    if (!this.selectedContent.value) {
      this.contentSelection.value = this.contentCollections.value[0]?.type_key ?? ''
      this.contentDraft.value = ''
    }
    if (this.openingDefault && !this.selectedContent.value) {
      this.openTool('account', true, 'replace')
      this.noCollectionsOnEntry.value = true
      return
    }
    this.openingDefault = false
    this.rememberWorkspace('replace')
  }

  private async updateRegistryMenu(request: number) {
    const result = await listRegistryRenderers()
    if (!this.currentCollectionRequest('registry', request)) return
    this.registry.value = result
    if (!result.collections.some(entry => entry.type_key === this.registrySelection.value)) this.registrySelection.value = ''
    this.rememberWorkspace('replace')
  }

  loadCollectionNavigation = async (tool: 'content' | 'registry', offset = 0) => {
    const request = ++this.collectionNavigationRequest
    this.collectionNavigationLoading.value = true
    this.collectionNavigationError.value = ''
    this.collectionPageError.value = ''
    try {
      if (tool === 'content') await this.updateContentMenu(offset, request)
      else await this.updateRegistryMenu(request)
    }
    catch (error: unknown) {
      if (!this.currentCollectionRequest(tool, request)) return
      if (error instanceof AdminContentError && error.status === 401) {
        await this.sessionChanged()
        return
      }
      const message = error instanceof AdminContentError && error.status === 403 ? 'admin.access_denied' : 'admin.unavailable'
      if (offset > 0) this.collectionPageError.value = message
      else this.collectionNavigationError.value = message
    }
    finally {
      if (request === this.collectionNavigationRequest) this.collectionNavigationLoading.value = false
    }
  }

  selectContent = (key: string) => {
    if (this.locked()) return
    if (key === this.contentSelection.value && key !== portalHomeTypeKey) return
    const request = ++this.contentSelectionRequest
    if (key === portalHomeTypeKey) void this.openPortalHome(request)
    else this.navigate(() => { this.openContentSelection(key) })
  }

  private async openPortalHome(request: number) {
    const from = this.router.currentRoute.value.fullPath
    const current = () => this.isActive() && this.activeTool.value === 'content' &&
      this.router.currentRoute.value.fullPath === from && this.contentSelectionRequest === request
    this.collectionPageError.value = ''
    try {
      const itemID = await readPortalHomeItem() ?? ''
      if (this.contentSelection.value === portalHomeTypeKey && this.contentDraft.value === itemID) return
      if (current()) this.navigate(() => { this.openContentSelection(portalHomeTypeKey, itemID) })
    }
    catch (error: unknown) {
      if (!current()) return
      if (error instanceof AdminContentError && error.status === 401) await this.sessionChanged()
      else this.collectionPageError.value = 'admin.unavailable'
    }
  }

  private openContentSelection(key: string, itemID = '') {
    if (this.contentSelection.value === key && this.contentDraft.value === itemID) return
    this.editingState.value = { dirty: false, busy: false }
    this.contentSelection.value = key
    this.contentDraft.value = itemID
    this.rememberWorkspace('push')
    void this.focusHeading()
  }

  selectDraft = (id: string) => {
    if (this.returningToDraftList.value || this.contentDraft.value === id) return
    this.contentDraft.value = id
    if (id) {
      this.rememberWorkspace('push')
      return
    }
    this.editingState.value = { dirty: false, busy: false }
    const route = this.router.currentRoute.value
    const list = this.router.resolve({ query: { ...route.query, draft: undefined }, hash: route.hash })
    if (this.router.options.history.state.back === list.fullPath) {
      this.returningToDraftList.value = true
      this.router.back()
    } else this.rememberWorkspace('replace')
  }

  selectRegistry = (key = '', create = false, focus: () => Promise<void> = this.focusHeading) => {
    if (key === this.registrySelection.value && create === this.registryCreating.value) return
    this.navigate(() => {
      this.editingState.value = { dirty: false, busy: false }
      this.registrySelection.value = key
      this.registryCreating.value = create
      this.rememberWorkspace('push')
      ++this.registryForm.value
      void focus()
    })
  }

  refreshCollectionSummary = (entry: RegistryCollection) => {
    if (!this.registry.value) return
    const previous = this.registry.value.collections.find(item => item.type_key === entry.type_key)
    const { type_id, type_key, display_name, display_names, icon_svg, enabled } = entry
    const summary = { type_id, type_key, display_name, display_names, icon_svg, enabled, can_extend_field_access: previous?.can_extend_field_access ?? false }
    this.registry.value = {
      ...this.registry.value,
      items: this.registry.value.items.map(item => item.type_key === entry.type_key ? { ...item, available: false } : item),
      collections: [...this.registry.value.collections.filter(item => item.type_key !== entry.type_key), summary]
        .sort((first, second) => first.type_key.localeCompare(second.type_key)),
    }
    if (!previous || previous.enabled !== entry.enabled) void this.loadCollectionNavigation('registry')
  }

  collectionSaved = (entry: RegistryCollection) => {
    const previous = this.registry.value?.collections.find(item => item.type_key === entry.type_key)
    const disabledNow = !entry.enabled && previous?.enabled
    this.refreshCollectionSummary(entry)
    this.registryCreating.value = false
    this.registrySelection.value = disabledNow ? '' : entry.type_key
    this.rememberWorkspace('replace')
    if (disabledNow) {
      this.editingState.value = { dirty: false, busy: false }
      this.notifyRegistryDisabled()
      void this.focusHeading()
    }
  }
}
