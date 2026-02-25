package tui

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jfrog/internal/artifactory"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.prompt.kind = promptNone
		m.prompt.message = ""
		m.prompt.expected = ""
		m.prompt.input.Blur()
		m.prompt.input.SetValue("")
		// If we were confirming a destructive action, clear pending.
		if m.pending != pendingNone {
			m.pending = pendingNone
			m.pendingOne = versionKey{}
			m.pendingBulkTargets = nil
			m.pendingBulkOrigin = viewBrowser
		}
		return m, nil
	case "enter":
		value := strings.TrimSpace(m.prompt.input.Value())
		kind := m.prompt.kind
		expected := m.prompt.expected
		m.prompt.kind = promptNone
		m.prompt.message = ""
		m.prompt.expected = ""
		m.prompt.input.Blur()
		m.prompt.input.SetValue("")

		switch kind {
		case promptRepoFilter:
			m.homeRepoFilter = value
			m.homeRepoSel = 0
			m.homeRepoScroll = 0
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
			return m, m.scheduleHomePreview()

		case promptPathFilter:
			m.homePathFilter = value
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
			return m, m.scheduleHomePreview()

		case promptComponentFilter:
			m.filterComponents = value
			m.compSel = 0
			m.compScroll = 0
			m.verSel = 0
			m.verScroll = 0
			m.fileSel = 0
			m.fileScroll = 0
			return m, nil

		case promptVersionFilter:
			m.filterVersions = value
			m.verSel = 0
			m.verScroll = 0
			m.fileSel = 0
			m.fileScroll = 0
			return m, nil

		case promptFileFilter:
			m.filterFiles = value
			m.fileSel = 0
			m.fileScroll = 0
			return m, nil

		case promptSmartMark:
			spec, err := parseSmartSpec(value)
			if err != nil {
				m.status = fmt.Sprintf("Smart invalido: %v", err)
				return m, nil
			}

			repo := strings.TrimSpace(m.repo)
			basePath := strings.Trim(strings.TrimSpace(m.basePath), "/")

			var components []string
			switch spec.scope {
			case "current":
				component := m.selectedComponentName()
				if component == "" {
					m.status = "Selecciona componente"
					return m, nil
				}
				components = []string{component}
			case "all":
				items := m.filteredComponents()
				components = make([]string, 0, len(items))
				for _, it := range items {
					if strings.TrimSpace(it.Name) == "" {
						continue
					}
					components = append(components, it.Name)
				}
				if len(components) == 0 {
					m.status = "No hay componentes"
					return m, nil
				}
			default:
				m.status = fmt.Sprintf("scope no soportado: %s", spec.scope)
				return m, nil
			}

			existing := map[string][]artifactory.FolderEntry{}
			for _, c := range components {
				if vs, ok := m.versionsCache[c]; ok {
					existing[c] = append([]artifactory.FolderEntry(nil), vs...)
					continue
				}
				k := browseKey{repo: repo, path: strings.Trim(strings.TrimSpace(joinPath(basePath, c)), "/")}
				if entry, ok := m.versionsPathCache[k]; ok {
					existing[c] = append([]artifactory.FolderEntry(nil), entry.items...)
				}
			}

			m.busy = true
			m.busyReason = "smart"
			m.status = "Smart: calculando..."
			return m, smartMarkCmd(m.client, repo, basePath, components, existing, spec)

		case promptSetBrowserPath:
			if strings.TrimSpace(m.repo) == "" {
				m.status = "No hay repo activo"
				return m, nil
			}
			m.basePath = strings.Trim(strings.TrimSpace(value), "/")
			m.pushHistory(m.basePath)
			m.filterComponents = ""
			m.filterVersions = ""
			m.filterFiles = ""
			m.status = "Cargando carpetas..."
			return m, m.loadComponents(true, false)

		case promptConfirmDeleteOne:
			if value != expected {
				m.status = "Borrado cancelado"
				m.pending = pendingNone
				m.pendingOne = versionKey{}
				return m, nil
			}
			if m.environment == "dev" || m.environment == "pro" {
				return m, m.openPrompt(promptConfirmEnv, fmt.Sprintf("Entorno %s. Escribe 'confirmar': ", m.environment), "confirmar", "")
			}
			return m, m.startDeleteOne()

		case promptConfirmBulk:
			if value != expected {
				m.status = "Borrado bulk cancelado"
				m.pending = pendingNone
				m.pendingBulkTargets = nil
				m.pendingBulkOrigin = viewBrowser
				return m, nil
			}
			if m.environment == "dev" || m.environment == "pro" {
				return m, m.openPrompt(promptConfirmEnv, fmt.Sprintf("Entorno %s. Escribe 'confirmar': ", m.environment), "confirmar", "")
			}
			return m, m.startDeleteBulk()

		case promptConfirmEnv:
			if value != expected {
				m.status = "Borrado cancelado (entorno protegido)"
				m.pending = pendingNone
				m.pendingOne = versionKey{}
				m.pendingBulkTargets = nil
				m.pendingBulkOrigin = viewBrowser
				return m, nil
			}
			switch m.pending {
			case pendingDeleteOne:
				return m, m.startDeleteOne()
			case pendingDeleteBulk:
				return m, m.startDeleteBulk()
			default:
				return m, nil
			}

		case promptExportPlan:
			path := strings.TrimSpace(value)
			if path == "" {
				m.status = "Ruta vacia"
				return m, nil
			}
			plan := m.buildDeletePlan()
			return m, exportPlanCmd(plan, path)
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.prompt.input, cmd = m.prompt.input.Update(msg)
	return m, cmd
}

func (m *Model) openPrompt(kind promptKind, message, expected, initial string) tea.Cmd {
	m.prompt.kind = kind
	m.prompt.message = message
	m.prompt.expected = expected
	m.prompt.input.SetValue(initial)
	m.prompt.input.CursorEnd()
	m.prompt.input.Focus()
	return textinput.Blink
}

func (m Model) handleHomeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "Q", "esc":
		return m, tea.Quit
	case "tab":
		m.typeahead = ""
		m.typeaheadAt = time.Time{}
		if m.homeFocus == homeFocusRepos {
			m.homeFocus = homeFocusArtifacts
		} else {
			m.homeFocus = homeFocusRepos
		}
		return m, nil
	case "up", "k":
		if m.homeFocus == homeFocusRepos {
			m.homeRepoSel = max(0, m.homeRepoSel-1)
			adjustScroll(&m.homeRepoScroll, m.homeRepoSel, len(m.filteredRepos()), m.homeListVisibleRows())
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
			return m, m.scheduleHomePreview()
		}
		m.homePreviewSel = max(0, m.homePreviewSel-1)
		adjustScroll(&m.homePreviewScroll, m.homePreviewSel, len(m.homePreview), m.homeListVisibleRows())
		return m, nil
	case "down", "j":
		if m.homeFocus == homeFocusRepos {
			total := len(m.filteredRepos())
			m.homeRepoSel = min(max(0, total-1), m.homeRepoSel+1)
			adjustScroll(&m.homeRepoScroll, m.homeRepoSel, total, m.homeListVisibleRows())
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
			return m, m.scheduleHomePreview()
		}
		total := len(m.homePreview)
		m.homePreviewSel = min(max(0, total-1), m.homePreviewSel+1)
		adjustScroll(&m.homePreviewScroll, m.homePreviewSel, total, m.homeListVisibleRows())
		return m, nil
	case "pgdown", "pgup":
		step := 6
		if msg.String() == "pgup" {
			step = -step
		}
		if m.homeFocus == homeFocusRepos {
			total := len(m.filteredRepos())
			m.homeRepoSel = min(max(0, total-1), max(0, m.homeRepoSel+step))
			adjustScroll(&m.homeRepoScroll, m.homeRepoSel, total, m.homeListVisibleRows())
			m.homePreviewSel = 0
			m.homePreviewScroll = 0
			return m, m.scheduleHomePreview()
		}
		total := len(m.homePreview)
		m.homePreviewSel = min(max(0, total-1), max(0, m.homePreviewSel+step))
		adjustScroll(&m.homePreviewScroll, m.homePreviewSel, total, m.homeListVisibleRows())
		return m, nil
	case "r", "R":
		m.status = "Cargando repositorios..."
		m.homePreviewCache = map[previewKey][]artifactory.ArtifactSearchResult{}
		return m, m.fetchReposCmd()
	case "f", "F":
		return m, m.openPrompt(promptRepoFilter, "Buscar repo (substring): ", "", m.homeRepoFilter)
	case "p", "P":
		return m, m.openPrompt(promptPathFilter, "Filtro artifacts (path/nombre substring): ", "", m.homePathFilter)
	case "y", "Y":
		url, ok := m.selectedHomeURL()
		if !ok {
			m.status = "No hay seleccion para copiar"
			return m, nil
		}
		if err := copyText(url); err != nil {
			m.status = fmt.Sprintf("No se pudo copiar URL: %v", err)
			return m, nil
		}
		m.status = "URL copiada"
		return m, nil
	case "o", "O":
		url, ok := m.selectedHomeURL()
		if !ok {
			m.status = "No hay seleccion para abrir"
			return m, nil
		}
		if err := openURL(url); err != nil {
			m.status = fmt.Sprintf("No se pudo abrir URL: %v", err)
			return m, nil
		}
		m.status = "Abriendo URL..."
		return m, nil
	case " ":
		return m.toggleMarkHomePreview()
	case "a", "A":
		return m.markAllHomePreview()
	case "c", "C":
		return m.clearHomeMarkedForSelectedRepo()
	case "b", "B":
		return m.openHomeBulkPreview()
	case "d", "D":
		return m.openHomeBulkPreviewAllArtifacts()
	case "enter":
		if m.homeFocus == homeFocusArtifacts {
			return m.openBrowserFromSelectedArtifact()
		}
		return m.openBrowserFromSelectedRepo()
	}

	if r, ok := typeaheadRune(msg); ok {
		query := m.appendTypeahead(r)
		switch m.homeFocus {
		case homeFocusRepos:
			repos := m.filteredRepos()
			keys := make([]string, 0, len(repos))
			for _, rp := range repos {
				keys = append(keys, rp.Key)
			}
			if idx := findPrefixMatch(query, keys); idx >= 0 {
				m.homeRepoSel = idx
				adjustScroll(&m.homeRepoScroll, m.homeRepoSel, len(repos), m.homeListVisibleRows())
				m.homePreviewSel = 0
				m.homePreviewScroll = 0
				return m, m.scheduleHomePreview()
			}
		case homeFocusArtifacts:
			items := make([]string, 0, len(m.homePreview))
			for _, a := range m.homePreview {
				items = append(items, strings.Trim(strings.TrimSpace(a.Path), "/")+"/"+a.Name)
			}
			if idx := findPrefixMatch(query, items); idx >= 0 {
				m.homePreviewSel = idx
				adjustScroll(&m.homePreviewScroll, m.homePreviewSel, len(m.homePreview), m.homeListVisibleRows())
				return m, nil
			}
		}
	}

	return m, nil
}

func (m Model) selectedHomePreviewArtifact() (artifactory.ArtifactSearchResult, bool) {
	if len(m.homePreview) == 0 {
		return artifactory.ArtifactSearchResult{}, false
	}
	idx := m.homePreviewSel
	if idx < 0 {
		idx = 0
	}
	if idx >= len(m.homePreview) {
		idx = len(m.homePreview) - 1
	}
	return m.homePreview[idx], true
}

func (m Model) selectedHomePreviewTarget() (deleteTarget, previewDeleteKey, bool) {
	artifact, ok := m.selectedHomePreviewArtifact()
	if !ok {
		return deleteTarget{}, previewDeleteKey{}, false
	}
	target, ok := previewDeleteTargetFromArtifact(artifact, m.client)
	if !ok {
		return deleteTarget{}, previewDeleteKey{}, false
	}
	return target, previewDeleteKeyFromTarget(target), true
}

func (m Model) homeMarkedCount(repo string) int {
	repo = strings.TrimSpace(repo)
	total := 0
	for k := range m.homeMarkedVersions {
		if strings.TrimSpace(k.repo) == repo {
			total++
		}
	}
	return total
}

func (m Model) toggleMarkHomePreview() (tea.Model, tea.Cmd) {
	if m.homeFocus != homeFocusArtifacts {
		m.status = "Pon el foco en Artifacts (preview) para marcar"
		return m, nil
	}
	target, key, ok := m.selectedHomePreviewTarget()
	if !ok {
		m.status = "No se puede derivar version desde este artifact"
		return m, nil
	}
	if _, exists := m.homeMarkedVersions[key]; exists {
		delete(m.homeMarkedVersions, key)
	} else {
		m.homeMarkedVersions[key] = target
	}
	m.status = fmt.Sprintf("Marcados preview: %d", m.homeMarkedCount(target.Repo))
	return m, nil
}

func (m Model) markAllHomePreview() (tea.Model, tea.Cmd) {
	if m.homeFocus != homeFocusArtifacts {
		m.status = "Pon el foco en Artifacts (preview) para marcar"
		return m, nil
	}
	if len(m.homePreview) == 0 {
		m.status = "No hay artifacts en preview"
		return m, nil
	}
	added := 0
	skipped := 0
	repo := m.selectedRepoKey()
	for _, a := range m.homePreview {
		target, ok := previewDeleteTargetFromArtifact(a, m.client)
		if !ok {
			skipped++
			continue
		}
		key := previewDeleteKeyFromTarget(target)
		if _, exists := m.homeMarkedVersions[key]; !exists {
			added++
		}
		m.homeMarkedVersions[key] = target
	}
	m.status = fmt.Sprintf("Marcados preview (all): +%d (skip:%d) | total repo: %d", added, skipped, m.homeMarkedCount(repo))
	return m, nil
}

func (m Model) clearHomeMarkedForSelectedRepo() (tea.Model, tea.Cmd) {
	repo := m.selectedRepoKey()
	if strings.TrimSpace(repo) == "" {
		m.status = "No hay repositorio seleccionado"
		return m, nil
	}
	removed := 0
	for k := range m.homeMarkedVersions {
		if strings.TrimSpace(k.repo) == repo {
			delete(m.homeMarkedVersions, k)
			removed++
		}
	}
	if removed == 0 {
		m.status = "No hay marcas en preview para este repo"
		return m, nil
	}
	m.status = fmt.Sprintf("Marcas preview limpiadas: %d", removed)
	return m, nil
}

func (m Model) openHomeBulkPreview() (tea.Model, tea.Cmd) {
	repo := m.selectedRepoKey()
	if strings.TrimSpace(repo) == "" {
		m.status = "No hay repositorio seleccionado"
		return m, nil
	}
	info, ok := m.homeRepoByKey[repo]
	if !ok {
		info = artifactory.Repository{Key: repo, Type: "?"}
	}
	if info.Type != "" && info.Type != "LOCAL" {
		m.status = fmt.Sprintf("Repo no LOCAL (%s). Borrado deshabilitado.", info.Type)
		return m, nil
	}

	plan := m.buildHomeDeletePlan(repo)
	if plan.Total == 0 {
		m.status = "No hay versiones marcadas en preview"
		return m, nil
	}
	m.bulkPreviewOrigin = viewHome
	m.bulkPreviewRepo = repo
	m.bulkPreviewHomeAll = false
	m.bulkPreviewPlan = plan
	m.bulkPreviewLines = buildBulkPreviewLines(plan)
	m.bulkPreviewSel = 0
	m.bulkPreviewScroll = 0
	m.bulkPreviewTotal = plan.Total
	m.view = viewBulkPreview
	return m, nil
}

func (m Model) openHomeBulkPreviewAllArtifacts() (tea.Model, tea.Cmd) {
	repo := m.selectedRepoKey()
	if strings.TrimSpace(repo) == "" {
		m.status = "No hay repositorio seleccionado"
		return m, nil
	}
	info, ok := m.homeRepoByKey[repo]
	if !ok {
		info = artifactory.Repository{Key: repo, Type: "?"}
	}
	if info.Type != "" && info.Type != "LOCAL" {
		m.status = fmt.Sprintf("Repo no LOCAL (%s). Borrado deshabilitado.", info.Type)
		return m, nil
	}
	if len(m.homePreview) == 0 {
		m.status = "No hay artifacts en preview"
		return m, nil
	}

	plan := m.buildHomeDeletePlanAllPreview(repo)
	if plan.Total == 0 {
		m.status = "No hay artifacts borrables en preview"
		return m, nil
	}
	m.bulkPreviewOrigin = viewHome
	m.bulkPreviewRepo = repo
	m.bulkPreviewHomeAll = true
	m.bulkPreviewPlan = plan
	m.bulkPreviewLines = buildBulkPreviewLines(plan)
	m.bulkPreviewSel = 0
	m.bulkPreviewScroll = 0
	m.bulkPreviewTotal = plan.Total
	m.view = viewBulkPreview
	return m, nil
}

func (m Model) openBrowserFromSelectedRepo() (tea.Model, tea.Cmd) {
	repo := m.selectedRepoKey()
	if repo == "" {
		m.status = "No hay repositorio seleccionado"
		return m, nil
	}
	info, ok := m.homeRepoByKey[repo]
	if !ok {
		info = artifactory.Repository{Key: repo, Type: "?"}
	}

	m.repo = repo
	m.repoType = info.Type
	m.basePath = ""
	m.initHistory()
	m.environment = environmentFromRepo(repo)
	m.focus = focusComponents
	m.filterComponents = ""
	m.filterVersions = ""
	m.filterFiles = ""
	m.components = nil
	m.versionsCache = map[string][]artifactory.FolderEntry{}
	m.filesCache = map[versionKey][]artifactory.ArtifactFile{}
	m.filesLoading = versionKey{}
	m.bulkSelectedComponents = map[string]bool{}
	m.bulkSelectedVersions = map[versionKey]bool{}
	m.preselectComponent = ""
	m.preselectVersion = ""
	m.view = viewBrowser
	m.status = "Cargando carpetas..."
	return m, m.loadComponents(true, false)
}

func (m Model) openBrowserFromSelectedArtifact() (tea.Model, tea.Cmd) {
	if len(m.homePreview) == 0 {
		m.status = "No hay artifacts en preview"
		return m, nil
	}
	if m.homePreviewSel >= len(m.homePreview) {
		m.homePreviewSel = len(m.homePreview) - 1
	}
	if m.homePreviewSel < 0 {
		m.homePreviewSel = 0
	}
	artifact := m.homePreview[m.homePreviewSel]

	repo := artifact.Repo
	info, ok := m.homeRepoByKey[repo]
	if !ok {
		info = artifactory.Repository{Key: repo, Type: "?"}
	}

	path := strings.Trim(strings.TrimSpace(artifact.Path), "/")
	if path == "." {
		path = ""
	}
	segs := []string{}
	if path != "" {
		segs = strings.Split(path, "/")
	}

	derived := path
	artifactID := ""
	version := ""
	if strings.HasPrefix(artifact.Name, "maven-metadata.xml") && len(segs) >= 2 {
		artifactID = segs[len(segs)-1]
		derived = strings.Join(segs[:len(segs)-1], "/")
	} else if len(segs) >= 3 {
		artifactID = segs[len(segs)-2]
		version = segs[len(segs)-1]
		derived = strings.Join(segs[:len(segs)-2], "/")
	}

	m.repo = repo
	m.repoType = info.Type
	m.basePath = strings.Trim(derived, "/")
	m.initHistory()
	m.homePathFilter = m.basePath
	m.environment = environmentFromRepo(repo)
	m.focus = focusComponents
	m.filterComponents = artifactID
	m.filterVersions = ""
	m.filterFiles = ""
	m.components = nil
	m.versionsCache = map[string][]artifactory.FolderEntry{}
	m.filesCache = map[versionKey][]artifactory.ArtifactFile{}
	m.filesLoading = versionKey{}
	m.bulkSelectedComponents = map[string]bool{}
	m.bulkSelectedVersions = map[versionKey]bool{}
	m.preselectComponent = artifactID
	m.preselectVersion = version
	m.view = viewBrowser
	m.status = "Cargando carpetas..."
	return m, m.loadComponents(true, false)
}

func (m Model) handleBrowserKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.busy {
		switch msg.String() {
		case "ctrl+c", "q", "Q", "esc":
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg.String() {
	case "ctrl+c", "q", "Q", "esc":
		return m, tea.Quit
	case "h", "H":
		m.view = viewHome
		m.homePathFilter = strings.Trim(m.basePath, "/")
		m.status = "Inicio"
		return m, m.scheduleHomePreview()
	case "tab":
		m.typeahead = ""
		m.typeaheadAt = time.Time{}
		switch m.focus {
		case focusComponents:
			m.focus = focusVersions
			return m, m.scheduleVersionsLoadImmediate()
		case focusVersions:
			m.focus = focusFiles
			// Load files on-demand when user focuses the files panel.
			return m, tea.Tick(m.browserDebounce, func(time.Time) tea.Msg { return debounceMsg{kind: "files"} })
		default:
			m.focus = focusComponents
		}
		return m, nil
	case "/":
		m.typeahead = ""
		m.typeaheadAt = time.Time{}
		switch m.focus {
		case focusComponents:
			return m, m.openPrompt(promptComponentFilter, "Filtro carpetas: ", "", m.filterComponents)
		case focusVersions:
			return m, m.openPrompt(promptVersionFilter, "Filtro versiones: ", "", m.filterVersions)
		default:
			return m, m.openPrompt(promptFileFilter, "Filtro ficheros: ", "", m.filterFiles)
		}
	case "p", "P":
		return m, m.openPrompt(promptSetBrowserPath, "Ir a path (vacio=root): ", "", m.basePath)
	case "r", "R":
		return m, m.loadComponents(false, true)
	case "g":
		// Go to root quickly.
		m.basePath = ""
		m.pushHistory(m.basePath)
		m.filterComponents = ""
		m.filterVersions = ""
		m.filterFiles = ""
		m.status = "Cargando carpetas..."
		return m, m.loadComponents(true, false)
	case "[":
		if !m.canBack() {
			m.status = "No hay atras"
			return m, nil
		}
		m.pathHistoryIdx--
		m.basePath = m.pathHistory[m.pathHistoryIdx]
		m.filterComponents = ""
		m.filterVersions = ""
		m.filterFiles = ""
		m.status = "Cargando carpetas..."
		return m, m.loadComponents(true, false)
	case "]":
		if !m.canForward() {
			m.status = "No hay adelante"
			return m, nil
		}
		m.pathHistoryIdx++
		m.basePath = m.pathHistory[m.pathHistoryIdx]
		m.filterComponents = ""
		m.filterVersions = ""
		m.filterFiles = ""
		m.status = "Cargando carpetas..."
		return m, m.loadComponents(true, false)
	case "left", "backspace", "u":
		if strings.Trim(m.basePath, "/") == "" {
			m.status = "Ya estas en (root)"
			return m, nil
		}
		m.basePath = parentPath(m.basePath)
		m.pushHistory(m.basePath)
		m.filterComponents = ""
		m.filterVersions = ""
		m.filterFiles = ""
		m.status = "Cargando carpetas..."
		return m, m.loadComponents(true, false)
	case "right", "l", "L":
		switch m.focus {
		case focusComponents:
			component := m.selectedComponentName()
			if component == "" {
				m.status = "No hay carpeta seleccionada"
				return m, nil
			}
			m.basePath = joinPath(m.basePath, component)
		case focusVersions:
			component := m.selectedComponentName()
			version := m.selectedVersionName()
			if component == "" || version == "" {
				m.status = "Selecciona carpeta para entrar"
				return m, nil
			}
			m.basePath = joinPath(joinPath(m.basePath, component), version)
		default:
			m.status = "No se puede entrar en un fichero"
			return m, nil
		}
		m.pushHistory(m.basePath)
		m.filterComponents = ""
		m.filterVersions = ""
		m.filterFiles = ""
		m.status = "Cargando carpetas..."
		return m, m.loadComponents(true, false)
	case "y", "Y":
		url, ok := m.selectedBrowserURL()
		if !ok {
			m.status = "No hay seleccion para copiar"
			return m, nil
		}
		if err := copyText(url); err != nil {
			m.status = fmt.Sprintf("No se pudo copiar URL: %v", err)
			return m, nil
		}
		m.status = "URL copiada"
		return m, nil
	case "o", "O":
		url, ok := m.selectedBrowserURL()
		if !ok {
			m.status = "No hay seleccion para abrir"
			return m, nil
		}
		if err := openURL(url); err != nil {
			m.status = fmt.Sprintf("No se pudo abrir URL: %v", err)
			return m, nil
		}
		m.status = "Abriendo URL..."
		return m, nil
	case " ":
		return m.toggleMark()
	case "m", "M":
		return m.toggleMarkComponent()
	case "v", "V":
		return m.toggleMarkVersion()
	case "a", "A":
		return m.markAllInFocus()
	case "c", "C":
		m.bulkSelectedComponents = map[string]bool{}
		m.bulkSelectedVersions = map[versionKey]bool{}
		m.status = "Marcas limpiadas"
		return m, nil
	case "s", "S":
		return m, m.openPrompt(promptSmartMark, "Smart (age>30 | keep=5 | re=... | scope=current|all): ", "", "")
	case "b", "B":
		if m.repoType != "" && m.repoType != "LOCAL" {
			m.status = fmt.Sprintf("Repo no LOCAL (%s). Borrado deshabilitado.", m.repoType)
			return m, nil
		}
		plan := m.buildDeletePlan()
		if plan.Total == 0 {
			m.status = "No hay elementos marcados"
			return m, nil
		}
		m.bulkPreviewOrigin = viewBrowser
		m.bulkPreviewRepo = strings.TrimSpace(m.repo)
		m.bulkPreviewHomeAll = false
		m.bulkPreviewPlan = plan
		m.bulkPreviewLines = buildBulkPreviewLines(plan)
		m.bulkPreviewSel = 0
		m.bulkPreviewScroll = 0
		m.bulkPreviewTotal = plan.Total
		m.view = viewBulkPreview
		return m, nil
	case "d", "D":
		return m.startDeleteOneFlow()
	case "enter":
		// Load/refresh files for selected version.
		component := m.selectedComponentName()
		version := m.selectedVersionName()
		if component == "" {
			m.status = "Selecciona componente"
			return m, nil
		}
		if _, ok := m.versionsCache[component]; !ok {
			m.status = "Cargando versiones..."
			return m, m.scheduleVersionsLoadImmediate()
		}
		if version == "" {
			m.status = "Selecciona version"
			return m, nil
		}
		key := versionKey{component: component, version: version}
		delete(m.filesCache, key)
		m.focus = focusFiles
		m.status = fmt.Sprintf("Cargando %s/%s...", component, version)
		return m, m.fetchFilesCmd()

	case "up", "k":
		return m.moveSelection(-1)
	case "down", "j":
		return m.moveSelection(1)
	case "pgdown", "pgup":
		step := 6
		if msg.String() == "pgup" {
			step = -step
		}
		return m.moveSelection(step)
	}

	if r, ok := typeaheadRune(msg); ok {
		query := m.appendTypeahead(r)
		switch m.focus {
		case focusComponents:
			items := m.filteredComponents()
			names := make([]string, 0, len(items))
			for _, it := range items {
				names = append(names, it.Name)
			}
			if idx := findPrefixMatch(query, names); idx >= 0 {
				m.compSel = idx
				adjustScroll(&m.compScroll, m.compSel, len(items), m.browserComponentsVisibleRows())
				m.verSel = 0
				m.verScroll = 0
				m.fileSel = 0
				m.fileScroll = 0
				return m, nil
			}
		case focusVersions:
			component := m.selectedComponentName()
			if _, ok := m.versionsCache[component]; !ok {
				m.status = "Cargando versiones..."
				return m, m.scheduleVersionsLoadImmediate()
			}
			items := m.filteredVersions(component)
			names := make([]string, 0, len(items))
			for _, it := range items {
				names = append(names, it.Name)
			}
			if idx := findPrefixMatch(query, names); idx >= 0 {
				m.verSel = idx
				adjustScroll(&m.verScroll, m.verSel, len(items), m.browserVersionsVisibleRows())
				m.fileSel = 0
				m.fileScroll = 0
				return m, nil
			}
		case focusFiles:
			component := m.selectedComponentName()
			version := m.selectedVersionName()
			key := versionKey{component: component, version: version}
			items := m.filteredFiles(key)
			names := make([]string, 0, len(items))
			for _, it := range items {
				names = append(names, it.Name)
			}
			if idx := findPrefixMatch(query, names); idx >= 0 {
				m.fileSel = idx
				adjustScroll(&m.fileScroll, m.fileSel, len(items), m.browserFilesVisibleRows())
				return m, nil
			}
		}
	}

	return m, nil
}

func (m Model) toggleMark() (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusComponents:
		return m.toggleMarkComponent()
	case focusVersions:
		return m.toggleMarkVersion()
	default:
		m.status = "No se puede marcar un fichero"
		return m, nil
	}
}

func (m Model) toggleMarkComponent() (tea.Model, tea.Cmd) {
	component := m.selectedComponentName()
	if component == "" {
		m.status = "No hay componente seleccionado"
		return m, nil
	}
	if m.bulkSelectedComponents[component] {
		delete(m.bulkSelectedComponents, component)
	} else {
		m.bulkSelectedComponents[component] = true
		// Remove version marks inside this component to avoid redundancy.
		for k := range m.bulkSelectedVersions {
			if k.component == component {
				delete(m.bulkSelectedVersions, k)
			}
		}
	}
	m.status = fmt.Sprintf("Marcados: %d comp, %d vers", len(m.bulkSelectedComponents), len(m.bulkTargetsVersionsOnly()))
	return m, nil
}

func (m Model) toggleMarkVersion() (tea.Model, tea.Cmd) {
	component := m.selectedComponentName()
	version := m.selectedVersionName()
	if component == "" || version == "" {
		m.status = "No hay componente/version seleccionados"
		return m, nil
	}
	if m.bulkSelectedComponents[component] {
		m.status = "El componente esta marcado. Desmarcalo para marcar versiones individuales"
		return m, nil
	}
	key := versionKey{component: component, version: version}
	if m.bulkSelectedVersions[key] {
		delete(m.bulkSelectedVersions, key)
	} else {
		m.bulkSelectedVersions[key] = true
	}
	m.status = fmt.Sprintf("Marcados: %d comp, %d vers", len(m.bulkSelectedComponents), len(m.bulkTargetsVersionsOnly()))
	return m, nil
}

func (m Model) markAllInFocus() (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusComponents:
		items := m.filteredComponents()
		if len(items) == 0 {
			m.status = "No hay componentes"
			return m, nil
		}
		added := 0
		for _, it := range items {
			name := strings.TrimSpace(it.Name)
			if name == "" {
				continue
			}
			if !m.bulkSelectedComponents[name] {
				added++
			}
			m.bulkSelectedComponents[name] = true
			for k := range m.bulkSelectedVersions {
				if k.component == name {
					delete(m.bulkSelectedVersions, k)
				}
			}
		}
		m.status = fmt.Sprintf("Marcados (all): +%d comp | total: %d comp, %d vers", added, len(m.bulkSelectedComponents), len(m.bulkTargetsVersionsOnly()))
		return m, nil

	case focusVersions:
		component := m.selectedComponentName()
		if component == "" {
			m.status = "Selecciona componente"
			return m, nil
		}
		if m.bulkSelectedComponents[component] {
			m.status = "El componente esta marcado. Desmarcalo para marcar versiones individuales"
			return m, nil
		}
		if _, ok := m.versionsCache[component]; !ok {
			m.status = "Cargando versiones..."
			return m, m.scheduleVersionsLoadImmediate()
		}
		versions := m.filteredVersions(component)
		if len(versions) == 0 {
			m.status = "No hay versiones"
			return m, nil
		}
		added := 0
		for _, v := range versions {
			name := strings.TrimSpace(v.Name)
			if name == "" {
				continue
			}
			k := versionKey{component: component, version: name}
			if !m.bulkSelectedVersions[k] {
				added++
			}
			m.bulkSelectedVersions[k] = true
		}
		m.status = fmt.Sprintf("Marcados (all): +%d vers | total: %d comp, %d vers", added, len(m.bulkSelectedComponents), len(m.bulkTargetsVersionsOnly()))
		return m, nil

	default:
		m.status = "No se puede marcar en este panel"
		return m, nil
	}
}

func (m Model) bulkTargetsVersionsOnly() []versionKey {
	_, versions := m.bulkTargets()
	return versions
}

func buildBulkPreviewLines(plan deletePlan) []string {
	lines := make([]string, 0, len(plan.Targets))
	for _, t := range plan.Targets {
		kind := "VER "
		if t.Kind == "component" {
			kind = "COMP"
		} else if t.Kind == "artifact" {
			kind = "FILE"
		}
		path := strings.Trim(strings.TrimSpace(t.Path), "/")
		if path == "" {
			path = "(root)/"
		} else if t.Kind != "artifact" {
			path += "/"
		}
		lines = append(lines, fmt.Sprintf("%s  m:%s c:%s  %s", kind, fmtTS(t.Modified), fmtTS(t.Created), path))
	}
	return lines
}

func (m Model) startDeleteOneFlow() (tea.Model, tea.Cmd) {
	if !m.allowDelete {
		m.status = "Borrado deshabilitado (usa --allow-delete)"
		return m, nil
	}
	if m.repoType != "" && m.repoType != "LOCAL" {
		m.status = fmt.Sprintf("Repo no LOCAL (%s). Borrado deshabilitado.", m.repoType)
		return m, nil
	}
	component := m.selectedComponentName()
	version := m.selectedVersionName()
	if component == "" || version == "" {
		m.status = "Selecciona componente y version para borrar"
		return m, nil
	}
	m.pending = pendingDeleteOne
	m.pendingOne = versionKey{component: component, version: version}
	expected := fmt.Sprintf("BORRAR %s/%s", component, version)
	return m, m.openPrompt(promptConfirmDeleteOne, fmt.Sprintf("Escribe '%s' para confirmar: ", expected), expected, "")
}

func (m *Model) startDeleteOne() tea.Cmd {
	if m.pending != pendingDeleteOne {
		return nil
	}
	key := m.pendingOne
	m.pending = pendingNone
	m.pendingOne = versionKey{}
	m.busy = true
	m.busyReason = "delete"
	m.status = fmt.Sprintf("Borrando %s/%s...", key.component, key.version)
	repo := m.repo
	basePath := m.basePath
	return func() tea.Msg {
		ctx := context.Background()
		err := m.client.DeleteVersion(ctx, repo, basePath, key.component, key.version)
		return deleteOneDoneMsg{component: key.component, version: key.version, err: err}
	}
}

func (m *Model) startDeleteBulk() tea.Cmd {
	if m.pending != pendingDeleteBulk {
		return nil
	}
	targets := append([]deleteTarget(nil), m.pendingBulkTargets...)
	origin := m.pendingBulkOrigin
	m.pending = pendingNone
	m.pendingBulkTargets = nil
	m.pendingBulkOrigin = viewBrowser

	m.busy = true
	m.busyReason = "delete"
	m.status = "Borrando bulk..."
	return func() tea.Msg {
		ctx := context.Background()
		deletedC, failedC := 0, 0
		deletedV, failedV := 0, 0
		deletedA, failedA := 0, 0
		for _, t := range targets {
			repo := strings.TrimSpace(t.Repo)
			path := strings.Trim(strings.TrimSpace(t.Path), "/")
			kind := strings.TrimSpace(t.Kind)
			if kind == "" {
				kind = "version"
			}
			if repo == "" || path == "" {
				if kind == "component" {
					failedC++
				} else if kind == "artifact" {
					failedA++
				} else {
					failedV++
				}
				m.logger.Error("target invalido para borrado", "kind", kind, "repo", repo, "path", path)
				continue
			}
			if err := m.client.DeletePath(ctx, repo, path); err != nil {
				if kind == "component" {
					failedC++
					m.logger.Error("error borrando componente", "repo", repo, "path", path, "component", t.Component, "err", err)
				} else if kind == "artifact" {
					failedA++
					m.logger.Error("error borrando artifact", "repo", repo, "path", path, "err", err)
				} else {
					failedV++
					m.logger.Error("error borrando version", "repo", repo, "path", path, "component", t.Component, "version", t.Version, "err", err)
				}
				continue
			}
			if kind == "component" {
				deletedC++
			} else if kind == "artifact" {
				deletedA++
			} else {
				deletedV++
			}
		}
		return deleteBulkDoneMsg{
			deletedComponents: deletedC,
			failedComponents:  failedC,
			deletedVersions:   deletedV,
			failedVersions:    failedV,
			deletedArtifacts:  deletedA,
			failedArtifacts:   failedA,
			err:               nil,
			origin:            origin,
		}
	}
}

func (m Model) moveSelection(delta int) (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusComponents:
		total := len(m.filteredComponents())
		if total == 0 {
			return m, nil
		}
		m.compSel = min(max(0, total-1), max(0, m.compSel+delta))
		adjustScroll(&m.compScroll, m.compSel, total, m.browserComponentsVisibleRows())
		m.verSel = 0
		m.verScroll = 0
		m.fileSel = 0
		m.fileScroll = 0
		return m, nil
	case focusVersions:
		component := m.selectedComponentName()
		versionsAll, ok := m.versionsCache[component]
		if !ok {
			return m, m.scheduleVersionsLoad()
		}
		if len(versionsAll) == 0 {
			return m, nil
		}
		versions := m.filteredVersions(component)
		if len(versions) == 0 {
			return m, nil
		}
		total := len(versions)
		m.verSel = min(max(0, total-1), max(0, m.verSel+delta))
		adjustScroll(&m.verScroll, m.verSel, total, m.browserVersionsVisibleRows())
		m.fileSel = 0
		m.fileScroll = 0
		if m.focus == focusFiles {
			// If user is on files panel, debounce-load files for the new selection.
			return m, tea.Tick(m.browserDebounce, func(time.Time) tea.Msg { return debounceMsg{kind: "files"} })
		}
		return m, nil
	case focusFiles:
		component := m.selectedComponentName()
		version := m.selectedVersionName()
		key := versionKey{component: component, version: version}
		files := m.filteredFiles(key)
		if len(files) == 0 {
			return m, nil
		}
		m.fileSel = min(max(0, len(files)-1), max(0, m.fileSel+delta))
		adjustScroll(&m.fileScroll, m.fileSel, len(files), m.browserFilesVisibleRows())
		return m, nil
	}
	return m, nil
}

func (m Model) handleBulkPreviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	returnView := m.bulkPreviewOrigin
	if returnView != viewHome && returnView != viewBrowser {
		returnView = viewBrowser
	}
	switch msg.String() {
	case "ctrl+c", "q", "Q", "esc":
		m.view = returnView
		return m, nil
	case " ":
		return m.unmarkFromBulkPreview()
	case "x", "X":
		return m, m.openPrompt(promptExportPlan, "Exportar plan (.json o .csv): ", "", "")
	case "up", "k":
		m.bulkPreviewSel = max(0, m.bulkPreviewSel-1)
		adjustScroll(&m.bulkPreviewScroll, m.bulkPreviewSel, len(m.bulkPreviewLines), m.bulkPreviewVisibleRows())
		return m, nil
	case "down", "j":
		m.bulkPreviewSel = min(max(0, len(m.bulkPreviewLines)-1), m.bulkPreviewSel+1)
		adjustScroll(&m.bulkPreviewScroll, m.bulkPreviewSel, len(m.bulkPreviewLines), m.bulkPreviewVisibleRows())
		return m, nil
	case "pgdown", "pgup":
		step := 8
		if msg.String() == "pgup" {
			step = -step
		}
		m.bulkPreviewSel = min(max(0, len(m.bulkPreviewLines)-1), max(0, m.bulkPreviewSel+step))
		adjustScroll(&m.bulkPreviewScroll, m.bulkPreviewSel, len(m.bulkPreviewLines), m.bulkPreviewVisibleRows())
		return m, nil
	case "enter":
		if !m.allowDelete {
			m.status = "Borrado deshabilitado (usa --allow-delete)"
			m.view = returnView
			return m, nil
		}
		total := len(m.bulkPreviewPlan.Targets)
		if total == 0 {
			m.status = "No hay elementos marcados"
			m.view = returnView
			return m, nil
		}
		components, versions, artifacts := 0, 0, 0
		for _, t := range m.bulkPreviewPlan.Targets {
			switch strings.TrimSpace(t.Kind) {
			case "component":
				components++
			case "version":
				versions++
			default:
				artifacts++
			}
		}
		m.pending = pendingDeleteBulk
		m.pendingBulkTargets = append([]deleteTarget(nil), m.bulkPreviewPlan.Targets...)
		m.pendingBulkOrigin = returnView
		expected := fmt.Sprintf("BORRAR %d", total)
		return m, m.openPrompt(promptConfirmBulk, fmt.Sprintf("Vas a borrar %d componentes, %d versiones y %d artifacts. Escribe '%s': ", components, versions, artifacts, expected), expected, "")
	}

	if r, ok := typeaheadRune(msg); ok {
		query := m.appendTypeahead(r)
		if idx := findPrefixMatch(query, m.bulkPreviewLines); idx >= 0 {
			m.bulkPreviewSel = idx
			adjustScroll(&m.bulkPreviewScroll, m.bulkPreviewSel, len(m.bulkPreviewLines), m.bulkPreviewVisibleRows())
			return m, nil
		}
	}

	return m, nil
}

func (m Model) unmarkFromBulkPreview() (tea.Model, tea.Cmd) {
	if len(m.bulkPreviewPlan.Targets) == 0 || len(m.bulkPreviewLines) == 0 {
		m.status = "No hay items"
		return m, nil
	}
	if m.bulkPreviewSel < 0 {
		m.bulkPreviewSel = 0
	}
	if m.bulkPreviewSel >= len(m.bulkPreviewPlan.Targets) {
		m.bulkPreviewSel = len(m.bulkPreviewPlan.Targets) - 1
	}

	t := m.bulkPreviewPlan.Targets[m.bulkPreviewSel]
	switch m.bulkPreviewOrigin {
	case viewHome:
		if m.bulkPreviewHomeAll {
			idx := m.bulkPreviewSel
			if idx >= 0 && idx < len(m.bulkPreviewPlan.Targets) {
				m.bulkPreviewPlan.Targets = append(m.bulkPreviewPlan.Targets[:idx], m.bulkPreviewPlan.Targets[idx+1:]...)
				m.bulkPreviewPlan.Total = len(m.bulkPreviewPlan.Targets)
			}
		} else {
			delete(m.homeMarkedVersions, previewDeleteKeyFromTarget(t))
		}
	default:
		switch t.Kind {
		case "component":
			if t.Component != "" {
				delete(m.bulkSelectedComponents, t.Component)
			}
		case "version":
			if t.Component != "" && t.Version != "" {
				delete(m.bulkSelectedVersions, versionKey{component: t.Component, version: t.Version})
			}
		}
	}

	var plan deletePlan
	if m.bulkPreviewOrigin == viewHome {
		if m.bulkPreviewHomeAll {
			plan = m.bulkPreviewPlan
		} else {
			plan = m.buildHomeDeletePlan(m.bulkPreviewRepo)
		}
	} else {
		plan = m.buildDeletePlan()
	}
	m.bulkPreviewPlan = plan
	m.bulkPreviewLines = buildBulkPreviewLines(plan)
	m.bulkPreviewTotal = plan.Total
	if m.bulkPreviewTotal == 0 {
		if m.bulkPreviewOrigin == viewHome {
			m.view = viewHome
		} else {
			m.view = viewBrowser
		}
		m.status = "No queda nada marcado"
		return m, nil
	}
	m.bulkPreviewSel = min(m.bulkPreviewSel, len(m.bulkPreviewLines)-1)
	adjustScroll(&m.bulkPreviewScroll, m.bulkPreviewSel, len(m.bulkPreviewLines), m.bulkPreviewVisibleRows())
	m.status = "Item desmarcado"
	return m, nil
}

func (m Model) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "q", "Q", "esc", "enter":
		m.view = m.helpPrevView
		return m, nil
	}
	return m, nil
}

func exportPlanCmd(plan deletePlan, path string) tea.Cmd {
	return func() tea.Msg {
		err := writePlan(plan, path)
		return exportDoneMsg{path: path, err: err}
	}
}

func writePlan(plan deletePlan, path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".json":
		// ok
	case ".csv":
		// ok
	default:
		return fmt.Errorf("extension no soportada: %s (usa .json o .csv)", ext)
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	switch ext {
	case ".json":
		b, jerr := json.MarshalIndent(plan, "", "  ")
		if jerr != nil {
			return jerr
		}
		if _, werr := f.Write(b); werr != nil {
			return werr
		}
		if _, werr := f.WriteString("\n"); werr != nil {
			return werr
		}
		return nil
	case ".csv":
		w := csv.NewWriter(f)
		if err := w.Write([]string{"kind", "repo", "base_path", "path", "component", "version", "created", "modified", "url"}); err != nil {
			return err
		}
		for _, t := range plan.Targets {
			if err := w.Write([]string{t.Kind, t.Repo, t.BasePath, t.Path, t.Component, t.Version, t.Created, t.Modified, t.URL}); err != nil {
				return err
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
		return nil
	}

	return errors.New("formato no soportado")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
