package tui

import "strings"

func (m *Model) selectedHomeURL() (string, bool) {
	if m.client == nil {
		return "", false
	}
	switch m.homeFocus {
	case homeFocusRepos:
		repo := m.selectedRepoKey()
		if repo == "" {
			return "", false
		}
		path := strings.Trim(strings.TrimSpace(m.homePathFilter), "/")
		url := m.client.ArtifactURL(repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}
		return url, true
	case homeFocusArtifacts:
		if len(m.homePreview) == 0 {
			return "", false
		}
		if m.homePreviewSel < 0 {
			m.homePreviewSel = 0
		}
		if m.homePreviewSel >= len(m.homePreview) {
			m.homePreviewSel = len(m.homePreview) - 1
		}
		a := m.homePreview[m.homePreviewSel]
		repo := strings.TrimSpace(a.Repo)
		if repo == "" {
			return "", false
		}
		path := strings.Trim(strings.TrimSpace(a.Path), "/")
		if path == "." {
			path = ""
		}
		path = joinPath(path, a.Name)
		return m.client.ArtifactURL(repo, path), true
	default:
		return "", false
	}
}

func (m *Model) selectedBrowserURL() (string, bool) {
	if m.client == nil {
		return "", false
	}
	repo := strings.TrimSpace(m.repo)
	if repo == "" {
		return "", false
	}

	component := m.selectedComponentName()
	version := m.selectedVersionName()

	switch m.focus {
	case focusComponents:
		if component == "" {
			return "", false
		}
		path := joinPath(m.basePath, component)
		url := m.client.ArtifactURL(repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}
		return url, true

	case focusVersions:
		if component == "" {
			return "", false
		}
		path := joinPath(m.basePath, component)
		if version != "" {
			path = joinPath(path, version)
		}
		url := m.client.ArtifactURL(repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}
		return url, true

	case focusFiles:
		if component == "" || version == "" {
			return "", false
		}
		key := versionKey{component: component, version: version}
		files, ok := m.filesCache[key]
		if !ok || len(files) == 0 || m.fileSel < 0 || m.fileSel >= len(files) {
			path := joinPath(joinPath(m.basePath, component), version)
			url := m.client.ArtifactURL(repo, path)
			if !strings.HasSuffix(url, "/") {
				url += "/"
			}
			return url, true
		}
		f := files[m.fileSel]
		path := joinPath(joinPath(joinPath(m.basePath, component), version), f.Name)
		return m.client.ArtifactURL(repo, path), true
	default:
		return "", false
	}
}
