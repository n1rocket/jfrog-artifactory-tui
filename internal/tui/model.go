package tui

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"jfrog/internal/artifactory"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type viewKind int

const (
	viewHome viewKind = iota
	viewBrowser
	viewBulkPreview
	viewHelp
)

type homeFocus int

const (
	homeFocusRepos homeFocus = iota
	homeFocusArtifacts
)

type browserFocus int

const (
	focusComponents browserFocus = iota
	focusVersions
	focusFiles
)

type promptKind int

const (
	promptNone promptKind = iota
	promptRepoFilter
	promptPathFilter
	promptComponentFilter
	promptVersionFilter
	promptFileFilter
	promptSmartMark
	promptSetBrowserPath
	promptConfirmDeleteOne
	promptConfirmBulk
	promptConfirmEnv
	promptExportPlan
)

type promptState struct {
	kind     promptKind
	message  string
	expected string
	input    textinput.Model
}

type previewKey struct {
	repo string
	path string
}

type browseKey struct {
	repo string
	path string
}

type folderCacheEntry struct {
	items     []artifactory.FolderEntry
	fetchedAt time.Time
}

type debounceMsg struct {
	kind string
	id   int
}

type reposLoadedMsg struct {
	repos []artifactory.Repository
	err   error
}

type previewLoadedMsg struct {
	key       previewKey
	artifacts []artifactory.ArtifactSearchResult
	err       error
	id        int
}

type componentsLoadedMsg struct {
	basePath   string
	components []artifactory.FolderEntry
	err        error
	id         int
	repo       string
}

type versionsLoadedMsg struct {
	component string
	versions  []artifactory.FolderEntry
	err       error
	id        int
	repo      string
	basePath  string
}

type filesLoadedMsg struct {
	component string
	version   string
	files     []artifactory.ArtifactFile
	err       error
}

type deleteOneDoneMsg struct {
	component string
	version   string
	err       error
}

type deleteBulkDoneMsg struct {
	deletedComponents int
	failedComponents  int
	deletedVersions   int
	failedVersions    int
	deletedArtifacts  int
	failedArtifacts   int
	err               error
	origin            viewKind
}

type exportDoneMsg struct {
	path string
	err  error
}

type smartMarkDoneMsg struct {
	repo     string
	basePath string
	add      []versionKey
	loaded   map[string][]artifactory.FolderEntry
	failed   int
	skipped  int
	err      error
}

type versionKey struct {
	component string
	version   string
}

type previewDeleteKey struct {
	repo string
	path string
}

type pendingActionKind int

const (
	pendingNone pendingActionKind = iota
	pendingDeleteOne
	pendingDeleteBulk
)

type Model struct {
	client      *artifactory.Client
	logger      *slog.Logger
	allowDelete bool

	width  int
	height int

	view         viewKind
	helpPrevView viewKind

	// prompt (modal input)
	prompt promptState

	// home
	homeRepos          []artifactory.Repository
	homeRepoByKey      map[string]artifactory.Repository
	homeRepoFilter     string
	homePathFilter     string
	homeFocus          homeFocus
	homeRepoSel        int
	homeRepoScroll     int
	homePreview        []artifactory.ArtifactSearchResult
	homePreviewSel     int
	homePreviewScroll  int
	homePreviewCache   map[previewKey][]artifactory.ArtifactSearchResult
	homePreviewLoading bool
	homePreviewReqID   int
	homePreviewPending previewKey
	homeMarkedVersions map[previewDeleteKey]deleteTarget

	// browser
	repo           string
	repoType       string
	basePath       string
	environment    string
	focus          browserFocus
	pathHistory    []string
	pathHistoryIdx int

	components           []artifactory.FolderEntry
	compSel              int
	compScroll           int
	filterComponents     string
	filterVersions       string
	filterFiles          string
	versionsCache        map[string][]artifactory.FolderEntry
	versionsReqID        int
	versionsPending      string
	verSel               int
	verScroll            int
	componentsReqID      int
	componentsReqKey     browseKey
	componentsReqReset   bool
	componentsCache      map[browseKey]folderCacheEntry
	versionsPathCache    map[browseKey]folderCacheEntry
	cacheTTL             time.Duration
	componentsRefreshing bool

	filesCache   map[versionKey][]artifactory.ArtifactFile
	filesLoading versionKey
	fileSel      int
	fileScroll   int

	bulkSelectedComponents map[string]bool
	bulkSelectedVersions   map[versionKey]bool

	preselectComponent string
	preselectVersion   string

	// bulk preview view
	bulkPreviewPlan    deletePlan
	bulkPreviewLines   []string
	bulkPreviewSel     int
	bulkPreviewScroll  int
	bulkPreviewTotal   int
	bulkPreviewOrigin  viewKind
	bulkPreviewRepo    string
	bulkPreviewHomeAll bool

	// pending confirmation flow
	pending            pendingActionKind
	pendingOne         versionKey
	pendingBulkTargets []deleteTarget
	pendingBulkOrigin  viewKind

	// status / busy
	status      string
	busy        bool
	busyReason  string
	typeahead   string
	typeaheadAt time.Time

	// timing
	homeDebounce    time.Duration
	browserDebounce time.Duration
}

func NewModel(client *artifactory.Client, logger *slog.Logger, allowDelete bool) Model {
	ti := textinput.New()
	ti.Placeholder = ""
	ti.CharLimit = 120
	ti.Width = 60

	return Model{
		client:      client,
		logger:      logger,
		allowDelete: allowDelete,

		view:         viewHome,
		helpPrevView: viewHome,

		prompt: promptState{kind: promptNone, input: ti},

		homeRepoByKey:      map[string]artifactory.Repository{},
		homePreviewCache:   map[previewKey][]artifactory.ArtifactSearchResult{},
		homeFocus:          homeFocusRepos,
		homeMarkedVersions: map[previewDeleteKey]deleteTarget{},

		versionsCache: map[string][]artifactory.FolderEntry{},
		filesCache:    map[versionKey][]artifactory.ArtifactFile{},

		bulkSelectedComponents: map[string]bool{},
		bulkSelectedVersions:   map[versionKey]bool{},
		bulkPreviewOrigin:      viewBrowser,

		status: "Cargando repositorios...",

		homeDebounce:    350 * time.Millisecond,
		browserDebounce: 250 * time.Millisecond,
		cacheTTL:        30 * time.Second,

		componentsCache:   map[browseKey]folderCacheEntry{},
		versionsPathCache: map[browseKey]folderCacheEntry{},
	}
}

func (m Model) Init() tea.Cmd {
	return m.fetchReposCmd()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.height = t.Height
		return m, nil

	case reposLoadedMsg:
		if t.err != nil {
			m.status = fmt.Sprintf("Error cargando repos: %v", t.err)
			return m, nil
		}
		m.homeRepos = t.repos
		m.homeRepoByKey = map[string]artifactory.Repository{}
		for _, r := range t.repos {
			m.homeRepoByKey[r.Key] = r
		}
		m.homeRepoSel = 0
		m.homeRepoScroll = 0
		m.homePreviewSel = 0
		m.homePreviewScroll = 0
		m.homePreview = nil
		m.homePreviewLoading = true
		m.status = fmt.Sprintf("Repositorios cargados: %d", len(t.repos))
		return m, m.scheduleHomePreview()

	case previewLoadedMsg:
		if t.id != m.homePreviewReqID {
			return m, nil
		}
		m.homePreviewLoading = false
		if t.err != nil {
			m.status = fmt.Sprintf("Error preview: %v", t.err)
			m.homePreview = nil
			return m, nil
		}
		m.homePreviewCache[t.key] = t.artifacts
		if t.key == m.homePreviewPending {
			m.homePreview = t.artifacts
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
		}
		return m, nil

	case componentsLoadedMsg:
		msgKey := browseKey{repo: strings.TrimSpace(t.repo), path: strings.Trim(strings.TrimSpace(t.basePath), "/")}
		if t.err == nil {
			m.componentsCache[msgKey] = folderCacheEntry{items: t.components, fetchedAt: time.Now()}
		}
		if t.id != m.componentsReqID {
			return m, nil
		}
		// This is the latest components request we kicked off (either blocking load
		// or background refresh). Clear the refresh indicator. Do not touch busy
		// unless it was a blocking components load.
		m.componentsRefreshing = false
		if t.err != nil {
			if m.busy && m.busyReason == "components" {
				m.busy = false
				m.busyReason = ""
			}
			m.status = fmt.Sprintf("Error cargando carpetas: %v", t.err)
			if m.componentsReqReset {
				m.components = nil
			}
			return m, nil
		}
		if m.busy && m.busyReason == "components" {
			m.busy = false
			m.busyReason = ""
		}
		// Ignore responses not matching the current view (paranoia). We already
		// cleared componentsRefreshing because the request finished.
		if strings.TrimSpace(m.repo) != strings.TrimSpace(t.repo) {
			return m, nil
		}
		if strings.Trim(m.basePath, "/") != strings.Trim(t.basePath, "/") {
			return m, nil
		}

		selectedName := m.selectedComponentName()
		m.components = t.components

		if m.componentsReqReset {
			m.compSel = 0
			m.compScroll = 0
			m.verSel = 0
			m.verScroll = 0
			m.fileSel = 0
			m.fileScroll = 0
			m.versionsCache = map[string][]artifactory.FolderEntry{}
			m.filesCache = map[versionKey][]artifactory.ArtifactFile{}
			m.filesLoading = versionKey{}
		} else if selectedName != "" {
			// Preserve selection on refresh.
			filtered := m.filteredComponents()
			for i, item := range filtered {
				if item.Name == selectedName {
					m.compSel = i
					break
				}
			}
			adjustScroll(&m.compScroll, m.compSel, len(filtered), m.browserComponentsVisibleRows())
		}

		if len(m.components) == 0 {
			m.status = "No se encontraron carpetas en este path"
		} else {
			m.status = fmt.Sprintf("Carpetas: %d", len(m.components))
		}

		// Preselect component if requested (from preview).
		if m.preselectComponent != "" {
			filtered := m.filteredComponents()
			for i, item := range filtered {
				if item.Name == m.preselectComponent {
					m.compSel = i
					break
				}
			}
			// Keep preselectComponent until we successfully load versions (if any).
		}

		// Avoid loading versions on every navigation; only auto-load when we need
		// to preselect a specific version (coming from Home preview).
		if m.preselectComponent != "" {
			selected := m.selectedComponentName()
			if selected != m.preselectComponent {
				// Couldn't find the component. Clear the preselect hints.
				m.preselectComponent = ""
				m.preselectVersion = ""
				return m, nil
			}
			if m.preselectVersion != "" {
				return m, m.scheduleVersionsLoadImmediate()
			}
			m.preselectComponent = ""
		}
		return m, nil

	case versionsLoadedMsg:
		cacheKey := browseKey{repo: strings.TrimSpace(t.repo), path: strings.Trim(strings.TrimSpace(joinPath(t.basePath, t.component)), "/")}
		if t.err == nil {
			m.versionsPathCache[cacheKey] = folderCacheEntry{items: t.versions, fetchedAt: time.Now()}
		}
		if t.id != m.versionsReqID {
			return m, nil
		}
		// Ignore outdated responses if we navigated.
		if strings.TrimSpace(m.repo) != strings.TrimSpace(t.repo) {
			return m, nil
		}
		if strings.Trim(m.basePath, "/") != strings.Trim(t.basePath, "/") {
			return m, nil
		}
		if t.err != nil {
			m.status = fmt.Sprintf("Error cargando versiones: %v", t.err)
			m.versionsCache[t.component] = []artifactory.FolderEntry{}
			return m, nil
		}

		prevVersion := ""
		prevFiltered := m.filteredVersions(t.component)
		if len(prevFiltered) > 0 && m.verSel >= 0 && m.verSel < len(prevFiltered) {
			prevVersion = prevFiltered[m.verSel].Name
		}

		m.versionsCache[t.component] = t.versions
		m.verSel = 0
		m.verScroll = 0
		if prevVersion != "" {
			newFiltered := m.filteredVersions(t.component)
			for i, v := range newFiltered {
				if v.Name == prevVersion {
					m.verSel = i
					break
				}
			}
		}
		m.fileSel = 0
		m.fileScroll = 0

		if m.preselectComponent == t.component && m.preselectVersion != "" {
			filtered := m.filteredVersions(t.component)
			for i, v := range filtered {
				if v.Name == m.preselectVersion {
					m.verSel = i
					break
				}
			}
			m.preselectComponent = ""
			m.preselectVersion = ""
		}
		return m, nil

	case filesLoadedMsg:
		m.filesLoading = versionKey{}
		if t.err != nil {
			m.status = fmt.Sprintf("Error cargando ficheros: %v", t.err)
			m.filesCache[versionKey{component: t.component, version: t.version}] = []artifactory.ArtifactFile{}
			return m, nil
		}
		key := versionKey{component: t.component, version: t.version}
		m.filesCache[key] = t.files
		m.fileSel = 0
		m.fileScroll = 0
		m.status = fmt.Sprintf("Ficheros: %d", len(t.files))
		return m, nil

	case deleteOneDoneMsg:
		m.busy = false
		m.busyReason = ""
		if t.err != nil {
			m.status = fmt.Sprintf("Error borrando: %v", t.err)
			return m, nil
		}
		m.status = fmt.Sprintf("Borrado %s/%s", t.component, t.version)
		// Invalidate caches for this component and reload versions.
		delete(m.bulkSelectedVersions, versionKey{component: t.component, version: t.version})
		delete(m.versionsCache, t.component)
		cacheKey := browseKey{
			repo: strings.TrimSpace(m.repo),
			path: strings.Trim(strings.TrimSpace(joinPath(m.basePath, t.component)), "/"),
		}
		delete(m.versionsPathCache, cacheKey)
		for k := range m.filesCache {
			if k.component == t.component {
				delete(m.filesCache, k)
			}
		}
		return m, m.scheduleVersionsLoadImmediate()

	case deleteBulkDoneMsg:
		m.busy = false
		m.busyReason = ""
		wasHomeAll := m.bulkPreviewHomeAll
		if t.err != nil {
			m.status = fmt.Sprintf("Error borrado bulk: %v", t.err)
			return m, nil
		}
		m.status = fmt.Sprintf(
			"Borrado bulk: comp %d ok/%d fail, vers %d ok/%d fail, art %d ok/%d fail",
			t.deletedComponents,
			t.failedComponents,
			t.deletedVersions,
			t.failedVersions,
			t.deletedArtifacts,
			t.failedArtifacts,
		)
		m.pending = pendingNone
		m.pendingBulkTargets = nil
		m.pendingBulkOrigin = viewBrowser
		m.bulkPreviewLines = nil
		m.bulkPreviewPlan = deletePlan{}
		m.bulkPreviewTotal = 0
		m.bulkPreviewHomeAll = false

		switch t.origin {
		case viewHome:
			if !wasHomeAll {
				repo := strings.TrimSpace(m.bulkPreviewRepo)
				if repo == "" {
					m.homeMarkedVersions = map[previewDeleteKey]deleteTarget{}
				} else {
					for k := range m.homeMarkedVersions {
						if strings.TrimSpace(k.repo) == repo {
							delete(m.homeMarkedVersions, k)
						}
					}
				}
			}
			m.view = viewHome
			m.homePreviewCache = map[previewKey][]artifactory.ArtifactSearchResult{}
			return m, m.scheduleHomePreview()
		default:
			// Clear browser marks + reload components.
			m.bulkSelectedComponents = map[string]bool{}
			m.bulkSelectedVersions = map[versionKey]bool{}
			m.view = viewBrowser
			return m, m.loadComponents(false, true)
		}

	case exportDoneMsg:
		if t.err != nil {
			m.status = fmt.Sprintf("Error exportando plan: %v", t.err)
			return m, nil
		}
		m.status = fmt.Sprintf("Plan exportado: %s", t.path)
		return m, nil

	case smartMarkDoneMsg:
		m.busy = false
		m.busyReason = ""
		if strings.TrimSpace(m.repo) != strings.TrimSpace(t.repo) || strings.Trim(m.basePath, "/") != strings.Trim(t.basePath, "/") {
			return m, nil
		}
		now := time.Now()
		for component, versions := range t.loaded {
			key := browseKey{repo: strings.TrimSpace(t.repo), path: strings.Trim(strings.TrimSpace(joinPath(t.basePath, component)), "/")}
			m.versionsPathCache[key] = folderCacheEntry{items: versions, fetchedAt: now}
			m.versionsCache[component] = versions
		}
		added := 0
		for _, k := range t.add {
			if m.bulkSelectedComponents[k.component] {
				continue
			}
			if !m.bulkSelectedVersions[k] {
				added++
			}
			m.bulkSelectedVersions[k] = true
		}
		msg := fmt.Sprintf("Smart: +%d vers", added)
		if t.skipped > 0 {
			msg += fmt.Sprintf(" | %d sin timestamp", t.skipped)
		}
		if t.failed > 0 {
			msg += fmt.Sprintf(" | %d fallos", t.failed)
		}
		if t.err != nil {
			msg += fmt.Sprintf(" | err: %v", t.err)
		}
		m.status = msg
		return m, nil

	case debounceMsg:
		switch t.kind {
		case "homePreview":
			if t.id != m.homePreviewReqID {
				return m, nil
			}
			return m, m.fetchHomePreviewCmd(t.id)
		case "versions":
			if t.id != m.versionsReqID {
				return m, nil
			}
			return m, m.fetchVersionsCmd(t.id)
		case "files":
			// We don't need id matching for files; it is user-driven.
			return m, m.fetchFilesCmd()
		}
		return m, nil

	case tea.KeyMsg:
		// Prompt modal has priority.
		if m.prompt.kind != promptNone {
			return m.handlePromptKey(t)
		}
		// Global help toggle.
		if t.String() == "?" || t.String() == "f1" {
			if m.view == viewHelp {
				m.view = m.helpPrevView
			} else {
				m.helpPrevView = m.view
				m.view = viewHelp
			}
			return m, nil
		}
		switch m.view {
		case viewHome:
			return m.handleHomeKey(t)
		case viewBrowser:
			return m.handleBrowserKey(t)
		case viewBulkPreview:
			return m.handleBulkPreviewKey(t)
		case viewHelp:
			return m.handleHelpKey(t)
		}
	}
	return m, nil
}

func (m Model) View() string {
	return render(m)
}

func (m *Model) fetchReposCmd() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		repos, err := m.client.ListRepositories(ctx)
		return reposLoadedMsg{repos: repos, err: err}
	}
}

func (m *Model) scheduleHomePreview() tea.Cmd {
	repo := m.selectedRepoKey()
	key := previewKey{repo: repo, path: strings.TrimSpace(m.homePathFilter)}
	m.homePreviewPending = key
	if repo == "" {
		m.homePreview = nil
		m.homePreviewLoading = false
		return nil
	}
	if cached, ok := m.homePreviewCache[key]; ok {
		m.homePreview = cached
		m.homePreviewLoading = false
		m.homePreviewSel = 0
		m.homePreviewScroll = 0
		return nil
	}
	m.homePreview = nil
	m.homePreviewLoading = true
	m.homePreviewReqID++
	id := m.homePreviewReqID
	return tea.Tick(m.homeDebounce, func(time.Time) tea.Msg { return debounceMsg{kind: "homePreview", id: id} })
}

func (m *Model) fetchHomePreviewCmd(id int) tea.Cmd {
	key := m.homePreviewPending
	return func() tea.Msg {
		ctx := context.Background()
		artifacts, err := m.client.SearchArtifacts(ctx, key.repo, key.path, 0)
		return previewLoadedMsg{key: key, artifacts: artifacts, err: err, id: id}
	}
}

func (m *Model) fetchComponentsCmd(repo, basePath string, id int) tea.Cmd {
	repo = strings.TrimSpace(repo)
	return func() tea.Msg {
		ctx := context.Background()
		components, err := m.client.ListFoldersMeta(ctx, repo, basePath, 2000)
		return componentsLoadedMsg{repo: repo, basePath: basePath, components: components, err: err, id: id}
	}
}

func (m *Model) loadComponents(reset bool, force bool) tea.Cmd {
	repo := strings.TrimSpace(m.repo)
	basePath := strings.Trim(strings.TrimSpace(m.basePath), "/")
	key := browseKey{repo: repo, path: basePath}

	if reset {
		m.focus = focusComponents
		m.compSel = 0
		m.compScroll = 0
		m.verSel = 0
		m.verScroll = 0
		m.fileSel = 0
		m.fileScroll = 0
		m.versionsCache = map[string][]artifactory.FolderEntry{}
		m.filesCache = map[versionKey][]artifactory.ArtifactFile{}
		m.filesLoading = versionKey{}
		m.bulkSelectedComponents = map[string]bool{}
		m.bulkSelectedVersions = map[versionKey]bool{}
	}

	if cached, ok := m.componentsCache[key]; ok {
		// Instant render from cache.
		m.components = cached.items
		m.busy = false
		m.busyReason = ""
		if reset {
			m.status = fmt.Sprintf("Carpetas (cache): %d", len(m.components))
		}

		// Optional: refresh in background if stale.
		if !force && time.Since(cached.fetchedAt) <= m.cacheTTL {
			return nil
		}
		m.componentsRefreshing = true
		m.status = "Refrescando carpetas..."
		m.componentsReqReset = false
		m.componentsReqKey = key
		m.componentsReqID++
		id := m.componentsReqID
		return m.fetchComponentsCmd(repo, basePath, id)
	}

	if !force {
		m.status = "Cargando carpetas..."
	} else {
		m.status = "Refrescando carpetas..."
	}
	m.componentsRefreshing = false
	m.componentsReqReset = reset
	m.componentsReqKey = key
	m.busy = true
	m.busyReason = "components"
	m.componentsReqID++
	id := m.componentsReqID
	return m.fetchComponentsCmd(repo, basePath, id)
}

func (m *Model) scheduleVersionsLoad() tea.Cmd {
	component := m.selectedComponentName()
	if component == "" {
		return nil
	}
	m.versionsPending = component
	if _, ok := m.versionsCache[component]; ok {
		return nil
	}
	cacheKey := browseKey{repo: strings.TrimSpace(m.repo), path: strings.Trim(strings.TrimSpace(joinPath(m.basePath, component)), "/")}
	if cached, ok := m.versionsPathCache[cacheKey]; ok {
		m.versionsCache[component] = cached.items
		if time.Since(cached.fetchedAt) <= m.cacheTTL {
			return nil
		}
		// stale: refresh in background
		m.status = "Refrescando versiones..."
	}
	m.versionsReqID++
	id := m.versionsReqID
	return tea.Tick(m.browserDebounce, func(time.Time) tea.Msg { return debounceMsg{kind: "versions", id: id} })
}

func (m *Model) scheduleVersionsLoadImmediate() tea.Cmd {
	component := m.selectedComponentName()
	if component == "" {
		return nil
	}
	m.versionsPending = component
	if _, ok := m.versionsCache[component]; ok {
		return nil
	}
	cacheKey := browseKey{repo: strings.TrimSpace(m.repo), path: strings.Trim(strings.TrimSpace(joinPath(m.basePath, component)), "/")}
	if cached, ok := m.versionsPathCache[cacheKey]; ok {
		m.versionsCache[component] = cached.items
		if time.Since(cached.fetchedAt) <= m.cacheTTL {
			return nil
		}
		// stale: refresh now
		m.status = "Refrescando versiones..."
	}
	m.versionsReqID++
	id := m.versionsReqID
	return tea.Tick(0, func(time.Time) tea.Msg { return debounceMsg{kind: "versions", id: id} })
}

func (m *Model) fetchVersionsCmd(id int) tea.Cmd {
	repo := m.repo
	basePath := m.basePath
	component := m.versionsPending
	return func() tea.Msg {
		ctx := context.Background()
		versions, err := m.client.ListFoldersMeta(ctx, repo, joinPath(basePath, component), 2000)
		return versionsLoadedMsg{repo: repo, basePath: basePath, component: component, versions: versions, err: err, id: id}
	}
}

func (m *Model) fetchFilesCmd() tea.Cmd {
	component := m.selectedComponentName()
	version := m.selectedVersionName()
	if component == "" || version == "" {
		return nil
	}
	key := versionKey{component: component, version: version}
	if _, ok := m.filesCache[key]; ok {
		return nil
	}
	m.filesLoading = key
	repo := m.repo
	versionPath := joinPath(joinPath(m.basePath, component), version)
	return func() tea.Msg {
		ctx := context.Background()
		files, err := m.client.ListFiles(ctx, repo, versionPath)
		return filesLoadedMsg{component: component, version: version, files: files, err: err}
	}
}

func (m *Model) selectedRepoKey() string {
	repos := m.filteredRepos()
	if len(repos) == 0 {
		return ""
	}
	if m.homeRepoSel >= len(repos) {
		m.homeRepoSel = len(repos) - 1
	}
	if m.homeRepoSel < 0 {
		m.homeRepoSel = 0
	}
	return repos[m.homeRepoSel].Key
}

func (m *Model) filteredRepos() []artifactory.Repository {
	if strings.TrimSpace(m.homeRepoFilter) == "" {
		return m.homeRepos
	}
	needle := strings.ToLower(strings.TrimSpace(m.homeRepoFilter))
	out := make([]artifactory.Repository, 0, len(m.homeRepos))
	for _, r := range m.homeRepos {
		if strings.Contains(strings.ToLower(r.Key), needle) {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) filteredComponents() []artifactory.FolderEntry {
	if strings.TrimSpace(m.filterComponents) == "" {
		return m.components
	}
	needle := strings.ToLower(strings.TrimSpace(m.filterComponents))
	out := make([]artifactory.FolderEntry, 0, len(m.components))
	for _, c := range m.components {
		if strings.Contains(strings.ToLower(c.Name), needle) {
			out = append(out, c)
		}
	}
	return out
}

func (m *Model) selectedComponentName() string {
	filtered := m.filteredComponents()
	if len(filtered) == 0 {
		return ""
	}
	if m.compSel >= len(filtered) {
		m.compSel = len(filtered) - 1
	}
	if m.compSel < 0 {
		m.compSel = 0
	}
	return filtered[m.compSel].Name
}

func (m *Model) selectedVersionName() string {
	component := m.selectedComponentName()
	if component == "" {
		return ""
	}
	versions := m.filteredVersions(component)
	if len(versions) == 0 {
		return ""
	}
	if m.verSel >= len(versions) {
		m.verSel = len(versions) - 1
	}
	if m.verSel < 0 {
		m.verSel = 0
	}
	return versions[m.verSel].Name
}

func (m *Model) filteredVersions(component string) []artifactory.FolderEntry {
	versions, ok := m.versionsCache[component]
	if !ok {
		return nil
	}
	if strings.TrimSpace(m.filterVersions) == "" {
		return versions
	}
	needle := strings.ToLower(strings.TrimSpace(m.filterVersions))
	out := make([]artifactory.FolderEntry, 0, len(versions))
	for _, v := range versions {
		if strings.Contains(strings.ToLower(v.Name), needle) {
			out = append(out, v)
		}
	}
	return out
}

func (m *Model) filteredFiles(key versionKey) []artifactory.ArtifactFile {
	files, ok := m.filesCache[key]
	if !ok {
		return nil
	}
	if strings.TrimSpace(m.filterFiles) == "" {
		return files
	}
	needle := strings.ToLower(strings.TrimSpace(m.filterFiles))
	out := make([]artifactory.ArtifactFile, 0, len(files))
	for _, f := range files {
		if strings.Contains(strings.ToLower(f.Name), needle) {
			out = append(out, f)
		}
	}
	return out
}

func joinPath(basePath, seg string) string {
	base := strings.Trim(strings.TrimSpace(basePath), "/")
	s := strings.Trim(strings.TrimSpace(seg), "/")
	if base == "" {
		return s
	}
	if s == "" {
		return base
	}
	return base + "/" + s
}

func parentPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts[:len(parts)-1], "/")
}

func environmentFromRepo(repo string) string {
	lower := strings.ToLower(repo)
	switch {
	case strings.Contains(lower, "dev"):
		return "dev"
	case strings.Contains(lower, "pro"):
		return "pro"
	case strings.Contains(lower, "snapshot"):
		return "snapshot"
	default:
		return ""
	}
}

func (m *Model) bulkTargets() ([]string, []versionKey) {
	components := make([]string, 0, len(m.bulkSelectedComponents))
	for c := range m.bulkSelectedComponents {
		components = append(components, c)
	}
	sort.Strings(components)

	versions := make([]versionKey, 0, len(m.bulkSelectedVersions))
	for v := range m.bulkSelectedVersions {
		if m.bulkSelectedComponents[v.component] {
			continue
		}
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool {
		if versions[i].component == versions[j].component {
			return versions[i].version < versions[j].version
		}
		return versions[i].component < versions[j].component
	})
	return components, versions
}
