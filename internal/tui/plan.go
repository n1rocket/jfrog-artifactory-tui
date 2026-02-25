package tui

import (
	"sort"
	"strings"
	"time"

	"jfrog/internal/artifactory"
)

type deleteTarget struct {
	Kind      string `json:"kind"` // "component", "version" or "artifact"
	Repo      string `json:"repo"`
	BasePath  string `json:"base_path"`
	Path      string `json:"path"` // path within repo (no leading slash)
	URL       string `json:"url"`
	Component string `json:"component,omitempty"`
	Version   string `json:"version,omitempty"`
	Created   string `json:"created"`
	Modified  string `json:"modified"`
}

type deletePlan struct {
	GeneratedAt string         `json:"generated_at"`
	BaseURL     string         `json:"base_url"`
	Total       int            `json:"total"`
	Targets     []deleteTarget `json:"targets"`
}

func (m *Model) buildDeletePlan() deletePlan {
	repo := strings.TrimSpace(m.repo)
	base := strings.Trim(strings.TrimSpace(m.basePath), "/")

	components, versions := m.bulkTargets()
	targets := make([]deleteTarget, 0, len(components)+len(versions))

	compMeta := map[string]artifactory.FolderEntry{}
	for _, c := range m.components {
		if strings.TrimSpace(c.Name) == "" {
			continue
		}
		compMeta[c.Name] = c
	}

	verMeta := map[versionKey]artifactory.FolderEntry{}
	for component, vs := range m.versionsCache {
		for _, v := range vs {
			k := versionKey{component: component, version: v.Name}
			verMeta[k] = v
		}
	}

	for _, c := range components {
		path := joinPath(base, c)
		meta := compMeta[c]
		url := ""
		if m.client != nil {
			url = m.client.ArtifactURL(repo, path)
			if !strings.HasSuffix(url, "/") {
				url += "/"
			}
		}
		targets = append(targets, deleteTarget{
			Kind:      "component",
			Repo:      repo,
			BasePath:  base,
			Path:      path,
			URL:       url,
			Component: c,
			Created:   orQ(meta.Created),
			Modified:  orQ(meta.Modified),
		})
	}

	for _, v := range versions {
		path := joinPath(joinPath(base, v.component), v.version)
		meta := verMeta[v]
		url := ""
		if m.client != nil {
			url = m.client.ArtifactURL(repo, path)
			if !strings.HasSuffix(url, "/") {
				url += "/"
			}
		}
		targets = append(targets, deleteTarget{
			Kind:      "version",
			Repo:      repo,
			BasePath:  base,
			Path:      path,
			URL:       url,
			Component: v.component,
			Version:   v.version,
			Created:   orQ(meta.Created),
			Modified:  orQ(meta.Modified),
		})
	}

	baseURL := ""
	if m.client != nil {
		baseURL = m.client.BaseURL()
	}
	return deletePlan{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		BaseURL:     baseURL,
		Total:       len(targets),
		Targets:     targets,
	}
}

func previewDeleteKeyFromTarget(t deleteTarget) previewDeleteKey {
	return previewDeleteKey{
		repo: strings.TrimSpace(t.Repo),
		path: strings.Trim(strings.TrimSpace(t.Path), "/"),
	}
}

func previewDeleteTargetFromArtifact(a artifactory.ArtifactSearchResult, client *artifactory.Client) (deleteTarget, bool) {
	repo := strings.TrimSpace(a.Repo)
	path := strings.Trim(strings.TrimSpace(a.Path), "/")
	if repo == "" || path == "" || path == "." {
		return deleteTarget{}, false
	}

	segments := strings.Split(path, "/")
	// Maven metadata at artifact root (group/artifact) is not a concrete version.
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.Name)), "maven-metadata.xml") && len(segments) < 3 {
		return deleteTarget{}, false
	}

	component := ""
	version := ""
	base := ""
	switch {
	case len(segments) >= 2:
		component = segments[len(segments)-2]
		version = segments[len(segments)-1]
		base = strings.Join(segments[:len(segments)-2], "/")
	case len(segments) == 1:
		version = segments[0]
	}

	url := ""
	if client != nil {
		url = client.ArtifactURL(repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}
	}

	return deleteTarget{
		Kind:      "version",
		Repo:      repo,
		BasePath:  strings.Trim(base, "/"),
		Path:      path,
		URL:       url,
		Component: component,
		Version:   version,
		Created:   orQ(a.Created),
		Modified:  orQ(a.Modified),
	}, true
}

func previewDeleteTargetFromArtifactFile(a artifactory.ArtifactSearchResult, client *artifactory.Client) (deleteTarget, bool) {
	repo := strings.TrimSpace(a.Repo)
	dir := strings.Trim(strings.TrimSpace(a.Path), "/")
	name := strings.TrimSpace(a.Name)
	if repo == "" || name == "" {
		return deleteTarget{}, false
	}
	if dir == "." {
		dir = ""
	}
	fullPath := joinPath(dir, name)
	if strings.TrimSpace(fullPath) == "" {
		return deleteTarget{}, false
	}

	url := ""
	if client != nil {
		url = client.ArtifactURL(repo, fullPath)
	}

	return deleteTarget{
		Kind:     "artifact",
		Repo:     repo,
		BasePath: dir,
		Path:     fullPath,
		URL:      url,
		Created:  orQ(a.Created),
		Modified: orQ(a.Modified),
	}, true
}

func (m *Model) buildHomeDeletePlan(repo string) deletePlan {
	repo = strings.TrimSpace(repo)
	targets := make([]deleteTarget, 0, len(m.homeMarkedVersions))
	for k, t := range m.homeMarkedVersions {
		if strings.TrimSpace(k.repo) != repo {
			continue
		}
		targets = append(targets, t)
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Path == targets[j].Path {
			return targets[i].Version < targets[j].Version
		}
		return targets[i].Path < targets[j].Path
	})

	baseURL := ""
	if m.client != nil {
		baseURL = m.client.BaseURL()
	}
	return deletePlan{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		BaseURL:     baseURL,
		Total:       len(targets),
		Targets:     targets,
	}
}

func (m *Model) buildHomeDeletePlanAllPreview(repo string) deletePlan {
	repo = strings.TrimSpace(repo)
	targets := make([]deleteTarget, 0, len(m.homePreview))
	seen := map[string]bool{}
	for _, a := range m.homePreview {
		if strings.TrimSpace(a.Repo) != repo {
			continue
		}
		t, ok := previewDeleteTargetFromArtifactFile(a, m.client)
		if !ok {
			continue
		}
		key := strings.TrimSpace(t.Repo) + "|" + strings.Trim(strings.TrimSpace(t.Path), "/")
		if seen[key] {
			continue
		}
		seen[key] = true
		targets = append(targets, t)
	}
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].Path < targets[j].Path
	})

	baseURL := ""
	if m.client != nil {
		baseURL = m.client.BaseURL()
	}
	return deletePlan{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		BaseURL:     baseURL,
		Total:       len(targets),
		Targets:     targets,
	}
}

func orQ(s string) string {
	if strings.TrimSpace(s) == "" {
		return "?"
	}
	return s
}
