package tui

import (
	"fmt"
	"strings"

	"jfrog/internal/artifactory"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	colorAccent = lipgloss.AdaptiveColor{Light: "#0B7285", Dark: "#22B8CF"}
	colorMuted  = lipgloss.AdaptiveColor{Light: "#6c757d", Dark: "#888888"}
	colorDanger = lipgloss.AdaptiveColor{Light: "#c92a2a", Dark: "#ff6b6b"}

	styleTitle       = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleHelp        = lipgloss.NewStyle().Foreground(colorMuted)
	styleAction      = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleActionMute  = lipgloss.NewStyle().Foreground(colorMuted)
	styleDanger      = lipgloss.NewStyle().Bold(true).Foreground(colorDanger)
	styleStatus      = lipgloss.NewStyle().Reverse(true)
	styleSelected    = lipgloss.NewStyle().Reverse(true)
	styleBorder      = lipgloss.NewStyle().Foreground(colorMuted)
	styleBorderFocus = lipgloss.NewStyle().Foreground(colorAccent)
)

func render(m Model) string {
	if m.width > 0 && m.height > 0 && (m.width < 70 || m.height < 18) {
		return fmt.Sprintf("Terminal demasiado pequena. Minimo recomendado: 70x18\nActual: %dx%d\n(q para salir)", m.width, m.height)
	}

	switch m.view {
	case viewHome:
		return renderHome(m)
	case viewBrowser:
		return renderBrowser(m)
	case viewBulkPreview:
		return renderBulkPreview(m)
	case viewHelp:
		return renderHelp(m)
	default:
		return "?"
	}
}

func renderHome(m Model) string {
	width := max(70, m.width)

	base := ""
	if m.client != nil {
		base = m.client.BaseURL()
	}
	if base == "" {
		base = "<base-url>"
	}
	title := styleTitle.Render(fmt.Sprintf("JFrog Artifacts TUI | %s | Inicio (repos + preview)", base))
	help := styleHelp.Render("TAB foco | f buscar repo | p filtro artifacts | SPACE marcar | b bulk marcas | d bulk todos | r refrescar | ENTER abrir | ? ayuda | q salir")

	topLines := []string{
		padOrTrim(title, width),
		padOrTrim(help, width),
		"",
	}

	panelH := m.homePanelHeight()
	leftW := max(26, width/3)
	rightW := width - leftW - 1

	repos := m.filteredRepos()
	repoItems := make([]string, 0, len(repos))
	for _, r := range repos {
		t := r.Type
		if t == "" {
			t = "?"
		}
		repoItems = append(repoItems, fmt.Sprintf("%-7s %s", t, r.Key))
	}
	leftTitle := fmt.Sprintf("Repositorios (%d)", len(repoItems))
	if strings.TrimSpace(m.homeRepoFilter) != "" {
		leftTitle = fmt.Sprintf("Repositorios (%d/%d)", len(repoItems), len(m.homeRepos))
	}
	leftBox := renderListBox(leftTitle, leftW, panelH, repoItems, m.homeRepoSel, m.homeRepoScroll, m.homeFocus == homeFocusRepos)

	artifactItems := make([]string, 0, len(m.homePreview))
	for _, a := range m.homePreview {
		created := fmtTS(a.Created)
		modified := fmtTS(a.Modified)
		prefix := "  "
		if t, ok := previewDeleteTargetFromArtifact(a, nil); ok {
			if _, marked := m.homeMarkedVersions[previewDeleteKeyFromTarget(t)]; marked {
				prefix = "* "
			}
		}
		artifactItems = append(artifactItems, prefix+fmt.Sprintf("m:%s c:%s  %s:%s/%s", modified, created, a.Repo, a.Path, a.Name))
	}
	rightTitle := fmt.Sprintf("Artifacts (preview) (%d)", len(artifactItems))
	rightBox := renderListBox(rightTitle, rightW, panelH, artifactItems, m.homePreviewSel, m.homePreviewScroll, m.homeFocus == homeFocusArtifacts)

	body := joinHorizontal(leftBox, rightBox)

	repoFilterLabel := m.homeRepoFilter
	if strings.TrimSpace(repoFilterLabel) == "" {
		repoFilterLabel = "*"
	}
	selectedRepo := m.selectedRepoKey()
	repoType := "?"
	if info, ok := m.homeRepoByKey[selectedRepo]; ok && info.Type != "" {
		repoType = info.Type
	}
	pathLabel := m.homePathFilter
	if strings.TrimSpace(pathLabel) == "" {
		pathLabel = "*"
	}
	markedPreview := m.homeMarkedCount(selectedRepo)
	loading := ""
	if m.homePreviewLoading {
		loading = " | Preview: cargando..."
	}
	status := fmt.Sprintf("Filtro repo: %s | Repo: %s (%s) | Filtro artifacts: %s | %d resultados | Marcados preview: %d%s | %s", repoFilterLabel, selectedRepo, repoType, pathLabel, len(m.homePreview), markedPreview, loading, m.status)
	statusLine := styleStatus.Render(padOrTrim(status, width))

	detail := ""
	if len(m.homePreview) > 0 && m.homePreviewSel >= 0 && m.homePreviewSel < len(m.homePreview) {
		a := m.homePreview[m.homePreviewSel]
		mark := ""
		if t, ok := previewDeleteTargetFromArtifact(a, nil); ok {
			if _, marked := m.homeMarkedVersions[previewDeleteKeyFromTarget(t)]; marked {
				mark = " [*]"
			}
		}
		detail = fmt.Sprintf("Seleccion: %s:%s/%s%s | c:%s | m:%s", a.Repo, a.Path, a.Name, mark, fmtTS(a.Created), fmtTS(a.Modified))
	}

	actions := styleAction.Render("[ENTER] Abrir") + styleActionMute.Render("  [SPACE] Marcar  [a] All  [c] Limpiar repo  [b] Bulk marcas  [d] Bulk todos  [TAB] Foco  [f] Buscar repo  [p] Filtro artifacts  [y] Copiar URL  [o] Abrir URL  [?] Ayuda  ") + styleDanger.Render("[Q] Salir")
	last := actions
	if m.prompt.kind != promptNone {
		last = padOrTrim(m.prompt.message+m.prompt.input.View(), width)
	}

	lines := append([]string{}, topLines...)
	lines = append(lines, body)
	lines = append(lines, padOrTrim(detail, width))
	lines = append(lines, statusLine)
	lines = append(lines, padOrTrim(last, width))

	return strings.Join(lines, "\n")
}

func renderBrowser(m Model) string {
	width := max(70, m.width)
	height := max(18, m.height)

	shownPath := strings.Trim(strings.TrimSpace(m.basePath), "/")
	if shownPath == "" {
		shownPath = "(root)"
	}

	del := "OFF"
	if m.allowDelete {
		del = "ON"
	}
	title := styleTitle.Render(fmt.Sprintf("JFrog Artifacts TUI | Repo: %s (%s) | Path: %s | DEL: %s", m.repo, m.repoType, shownPath, del))
	help := styleHelp.Render("TAB panel | / filtro (panel) | p path | g root | [ ] hist | r refrescar | LEFT/RIGHT navegar | ENTER ficheros | ? ayuda | q salir")

	topLines := []string{
		padOrTrim(title, width),
		padOrTrim(help, width),
		"",
	}

	panelH := m.browserPanelHeight()
	leftW := max(24, width/3)
	rightW := width - leftW - 1

	// Components list with mark indicators.
	filtered := m.filteredComponents()
	compItems := make([]string, 0, len(filtered))
	for _, item := range filtered {
		name := item.Name
		prefix := "  "
		if m.bulkSelectedComponents[name] {
			prefix = "* "
		} else if hasMarkedVersion(m.bulkSelectedVersions, name) {
			prefix = "+ "
		}
		compItems = append(compItems, prefix+fmt.Sprintf("m:%s c:%s  %s/", fmtTS(item.Modified), fmtTS(item.Created), name))
	}
	leftTitle := fmt.Sprintf("Carpetas (%d)", len(filtered))
	if strings.TrimSpace(m.filterComponents) != "" {
		leftTitle = fmt.Sprintf("Carpetas (%d/%d)", len(filtered), len(m.components))
	}
	if m.componentsRefreshing {
		leftTitle += " ~"
	}
	leftBox := renderListBox(leftTitle, leftW, panelH, compItems, m.compSel, m.compScroll, m.focus == focusComponents)

	// Versions list: only when loaded.
	component := m.selectedComponentName()
	var versionsAll []artifactory.FolderEntry
	if component != "" {
		versionsAll = m.versionsCache[component]
	}
	versions := m.filteredVersions(component)
	verItems := []string{}
	if component == "" {
		verItems = []string{}
	} else if _, ok := m.versionsCache[component]; !ok {
		verItems = []string{"(no cargado) TAB a Versiones o ENTER para cargar"}
	} else if len(versionsAll) == 0 {
		verItems = []string{"(sin versiones)"}
	} else if len(versions) == 0 {
		verItems = []string{"(sin match)"}
	} else {
		verItems = make([]string, 0, len(versions))
		for _, v := range versions {
			name := v.Name
			prefix := "  "
			if m.bulkSelectedVersions[versionKey{component: component, version: name}] {
				prefix = "* "
			}
			verItems = append(verItems, prefix+fmt.Sprintf("m:%s c:%s  %s/", fmtTS(v.Modified), fmtTS(v.Created), name))
		}
	}

	verBoxH := m.browserVersionsBoxHeight()
	filesBoxH := m.browserFilesBoxHeight()

	verTitle := "Versiones"
	if component != "" {
		if _, ok := m.versionsCache[component]; ok {
			if strings.TrimSpace(m.filterVersions) == "" {
				verTitle = fmt.Sprintf("Versiones (%d)", len(versionsAll))
			} else {
				verTitle = fmt.Sprintf("Versiones (%d/%d)", len(versions), len(versionsAll))
			}
		} else {
			verTitle = "Versiones (?)"
		}
	}
	rightTop := renderListBox(verTitle, rightW, verBoxH, verItems, m.verSel, m.verScroll, m.focus == focusVersions)

	// Files: loaded on demand.
	fileItems := []string{}
	version := m.selectedVersionName()
	key := versionKey{component: component, version: version}
	filesAll, filesOK := m.filesCache[key]
	files := m.filteredFiles(key)
	if component == "" || version == "" {
		fileItems = []string{}
	} else if m.filesLoading == key {
		fileItems = []string{"(cargando...)"} // command runs async
	} else if filesOK {
		if len(filesAll) == 0 {
			fileItems = []string{"(sin ficheros)"}
		} else if len(files) == 0 {
			fileItems = []string{"(sin match)"}
		} else {
			fileItems = make([]string, 0, len(files))
			for _, f := range files {
				fileItems = append(fileItems, fmt.Sprintf("m:%s c:%s  %s (%d B)", fmtTS(f.Modified), fmtTS(f.Created), f.Name, f.Size))
			}
		}
	} else {
		fileItems = []string{"(no cargado) TAB a Ficheros o ENTER para cargar"}
	}
	fileTitle := "Ficheros"
	if filesOK {
		if strings.TrimSpace(m.filterFiles) == "" {
			fileTitle = fmt.Sprintf("Ficheros (%d)", len(filesAll))
		} else {
			fileTitle = fmt.Sprintf("Ficheros (%d/%d)", len(files), len(filesAll))
		}
	}
	rightBottom := renderListBox(fileTitle, rightW, filesBoxH, fileItems, m.fileSel, m.fileScroll, m.focus == focusFiles)

	right := stackVertical(rightTop, rightBottom)
	body := joinHorizontal(leftBox, right)

	detail := ""
	switch m.focus {
	case focusComponents:
		if component != "" {
			mark := ""
			if m.bulkSelectedComponents[component] {
				mark = " [*]"
			} else if hasMarkedVersion(m.bulkSelectedVersions, component) {
				mark = " [+]"
			}
			p := "/" + strings.Trim(joinPath(m.basePath, component), "/") + "/"
			detail = fmt.Sprintf("Seleccion: %s:%s%s", m.repo, p, mark)
		}
	case focusVersions:
		if component != "" {
			version := m.selectedVersionName()
			if version != "" {
				mark := ""
				if m.bulkSelectedVersions[versionKey{component: component, version: version}] {
					mark = " [*]"
				}
				p := joinPath(joinPath(m.basePath, component), version)
				p = "/" + strings.Trim(p, "/") + "/"
				detail = fmt.Sprintf("Seleccion: %s:%s%s", m.repo, p, mark)
			} else {
				p := "/" + strings.Trim(joinPath(m.basePath, component), "/") + "/"
				detail = fmt.Sprintf("Seleccion: %s:%s", m.repo, p)
			}
		}
	case focusFiles:
		component := m.selectedComponentName()
		version := m.selectedVersionName()
		key := versionKey{component: component, version: version}
		files := m.filteredFiles(key)
		if component != "" && version != "" && len(files) > 0 && m.fileSel >= 0 && m.fileSel < len(files) {
			f := files[m.fileSel]
			p := joinPath(joinPath(m.basePath, component), version)
			p = "/" + strings.Trim(p, "/") + "/"
			detail = fmt.Sprintf("Archivo: %s:%s%s  (c:%s m:%s  %d B)", m.repo, p, f.Name, fmtTS(f.Created), fmtTS(f.Modified), f.Size)
		} else if component != "" && version != "" {
			p := joinPath(joinPath(m.basePath, component), version)
			p = "/" + strings.Trim(p, "/") + "/"
			detail = fmt.Sprintf("Seleccion: %s:%s", m.repo, p)
		}
	}

	markedC, markedV := m.bulkTargets()
	status := fmt.Sprintf(
		"Filtros: C:'%s' V:'%s' F:'%s' | Marcados: %d comp, %d vers | %s",
		orStar(m.filterComponents),
		orStar(m.filterVersions),
		orStar(m.filterFiles),
		len(markedC),
		len(markedV),
		m.status,
	)
	statusLine := styleStatus.Render(padOrTrim(status, width))
	actions := styleAction.Render("[SPACE] Marcar") +
		styleActionMute.Render("  [m] Comp  [v] Ver  [a] All  [s] Smart  [b] Bulk  [d] Borrar  [c] Limpiar  [y] Copiar URL  [o] Abrir URL  [H] Inicio  [?] Ayuda  ") +
		styleDanger.Render("[Q] Salir")
	last := actions
	if m.prompt.kind != promptNone {
		last = padOrTrim(m.prompt.message+m.prompt.input.View(), width)
	}

	lines := append([]string{}, topLines...)
	lines = append(lines, body)
	lines = append(lines, styleHelp.Render(padOrTrim(detail, width)))
	lines = append(lines, statusLine)
	lines = append(lines, padOrTrim(last, width))
	_ = height
	return strings.Join(lines, "\n")
}

func renderBulkPreview(m Model) string {
	width := max(70, m.width)
	height := max(18, m.height)

	repo := strings.TrimSpace(m.repo)
	base := strings.Trim(strings.TrimSpace(m.basePath), "/")
	if m.bulkPreviewOrigin == viewHome {
		repo = strings.TrimSpace(m.bulkPreviewRepo)
		base = "(multiple paths)"
	}
	if repo == "" {
		repo = "?"
	}
	if base == "" {
		base = "(root)"
	}

	titleText := "Resumen de borrado bulk"
	if !m.allowDelete {
		titleText += " (solo lectura)"
	}
	title := styleTitle.Render(titleText)
	help := styleHelp.Render("SPACE quitar | x exportar | ENTER continuar | q/Esc cancelar | UP/DOWN scroll | PgUp/PgDn | ? ayuda")
	header := []string{
		padOrTrim(title, width),
		padOrTrim(fmt.Sprintf("Repo: %s | Path: %s", repo, base), width),
		padOrTrim(fmt.Sprintf("Total: %d", m.bulkPreviewTotal), width),
		padOrTrim(help, width),
		"",
	}

	panelH := m.bulkPreviewPanelHeight()
	linesBox := renderListBox(fmt.Sprintf("Items a borrar (%d)", m.bulkPreviewTotal), width, panelH, m.bulkPreviewLines, m.bulkPreviewSel, m.bulkPreviewScroll, true)

	hint := padOrTrim(fmt.Sprintf("Confirmacion en el siguiente paso: BORRAR %d", m.bulkPreviewTotal), width)
	last := styleAction.Render("[SPACE] Quitar") + styleActionMute.Render("  [x] Exportar  [ENTER] Continuar  [?] Ayuda  ") + styleDanger.Render("[Q] Cancelar")
	if m.prompt.kind != promptNone {
		last = padOrTrim(m.prompt.message+m.prompt.input.View(), width)
	}

	out := append([]string{}, header...)
	out = append(out, linesBox)
	out = append(out, hint)
	out = append(out, padOrTrim(last, width))
	_ = height
	return strings.Join(out, "\n")
}

func renderHelp(m Model) string {
	width := max(70, m.width)

	title := styleTitle.Render("JFrog Artifacts TUI | Ayuda")
	help := styleHelp.Render("q/Esc/ENTER cerrar  |  ? alternar ayuda")

	lines := []string{
		padOrTrim(title, width),
		padOrTrim(help, width),
		"",
		styleTitle.Render("Inicio"),
		"  TAB: cambiar foco repos/preview",
		"  f: buscar repos por nombre (substring)",
		"  p: filtrar artifacts (preview) por path/nombre (substring)",
		"  SPACE: marcar/desmarcar version derivada del artifact en preview",
		"  a: marcar todas las versiones derivables del preview filtrado",
		"  c: limpiar marcas de preview del repo seleccionado",
		"  b: resumen de borrado bulk con marcas de preview",
		"  d: resumen de borrado bulk de todos los resultados del preview",
		"  r: refrescar repos",
		"  ENTER: abrir navegador (segun foco)",
		"  y: copiar URL seleccionada",
		"  o: abrir URL seleccionada en navegador",
		"",
		styleTitle.Render("Navegador"),
		"  TAB: cambiar foco Componentes/Versiones/Ficheros",
		"  /: filtro del panel activo (carpetas/versiones/ficheros)",
		"  p: ir a un path (editar el path actual)",
		"  g: ir a (root)",
		"  [: atras en historial, ]: adelante",
		"  LEFT/u: subir un nivel",
		"  RIGHT/l: entrar en carpeta (componentes o versiones)",
		"  ENTER: cargar/recargar ficheros de la version seleccionada",
		"  SPACE: marcar segun panel (componentes o versiones)",
		"  m: marcar/desmarcar componente (independiente del panel)",
		"  v: marcar/desmarcar version (independiente del panel)",
		"  a: marcar todo lo filtrado en el panel (componentes o versiones)",
		"  c: limpiar marcas",
		"  b: resumen de borrado bulk + confirmacion",
		"  d: borrar 1 version (con confirmacion)",
		"  s: smart marcar versiones (age>30 | keep=5 | re=... | scope=current|all)",
		"  y: copiar URL seleccionada",
		"  o: abrir URL seleccionada en navegador",
		"",
		styleTitle.Render("Borrado"),
		"  Para borrar, ejecuta con --allow-delete. Solo permitido en repos tipo LOCAL.",
		"  En dev/pro pide 'confirmar' adicional.",
		"  Bulk preview: SPACE quita item; x exportar plan (.json/.csv).",
		"",
		styleTitle.Render("Consejos"),
		"  Versiones y ficheros se cargan bajo demanda (TAB/ENTER) para que sea rapido.",
		"  Si algo no aparece, usa r para refrescar o ENTER para cargar ficheros.",
	}
	return strings.Join(wrapAndPad(lines, width), "\n")
}

func hasMarkedVersion(marks map[versionKey]bool, component string) bool {
	for k := range marks {
		if k.component == component {
			return true
		}
	}
	return false
}

func orStar(s string) string {
	if strings.TrimSpace(s) == "" {
		return "*"
	}
	return s
}

func fmtTS(value string) string {
	if strings.TrimSpace(value) == "" || value == "?" {
		return "?"
	}
	// 2026-02-13T13:42:00.123Z -> 2026-02-13 13:42
	if len(value) >= 16 {
		value = value[:16]
	}
	return strings.ReplaceAll(value, "T", " ")
}

func padOrTrim(s string, width int) string {
	if width <= 0 {
		return s
	}
	out := ansi.Truncate(s, width, "")
	w := ansi.StringWidth(out)
	if w < width {
		out += strings.Repeat(" ", width-w)
	}
	return out
}

func wrapAndPad(lines []string, width int) []string {
	if width <= 0 {
		return lines
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		// Preserve indentation for wrapped lines (help uses leading spaces).
		wrapped := ansi.Hardwrap(line, width, true)
		for _, part := range strings.Split(wrapped, "\n") {
			out = append(out, padOrTrim(part, width))
		}
	}
	return out
}

func renderListBox(title string, width, height int, items []string, selected, scroll int, focused bool) string {
	if width < 4 {
		width = 4
	}
	if height < 3 {
		height = 3
	}

	top := "+" + strings.Repeat("-", width-2) + "+"
	if title != "" && width > 4 {
		label := " " + title + " "
		b := []rune(top)
		for i, r := range []rune(label) {
			pos := 2 + i
			if pos >= width-2 {
				break
			}
			b[pos] = r
		}
		top = string(b)
	}

	borderStyle := styleBorder
	if focused {
		borderStyle = styleBorderFocus
	}

	out := make([]string, 0, height)
	out = append(out, borderStyle.Render(top))

	visibleRows := height - 2
	total := len(items)
	if selected < 0 {
		selected = 0
	}
	if total > 0 && selected >= total {
		selected = total - 1
	}

	adjustScroll(&scroll, selected, total, visibleRows)

	for row := 0; row < visibleRows; row++ {
		idx := scroll + row
		lineText := ""
		if idx >= 0 && idx < total {
			lineText = items[idx]
		}
		prefix := "  "
		if idx == selected {
			prefix = "> "
		}
		content := padOrTrim(prefix+lineText, width-2)
		line := borderStyle.Render("|") + content + borderStyle.Render("|")
		if focused && idx == selected {
			line = styleSelected.Render(line)
		}
		out = append(out, line)
	}
	out = append(out, borderStyle.Render("+"+strings.Repeat("-", width-2)+"+"))
	return strings.Join(out, "\n")
}

func joinHorizontal(left, right string) string {
	l := strings.Split(left, "\n")
	r := strings.Split(right, "\n")
	n := len(l)
	if len(r) > n {
		n = len(r)
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		ls := ""
		rs := ""
		if i < len(l) {
			ls = l[i]
		}
		if i < len(r) {
			rs = r[i]
		}
		out = append(out, ls+" "+rs)
	}
	return strings.Join(out, "\n")
}

func stackVertical(top, bottom string) string {
	if top == "" {
		return bottom
	}
	if bottom == "" {
		return top
	}
	return top + "\n" + bottom
}
