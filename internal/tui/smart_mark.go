package tui

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"jfrog/internal/artifactory"

	tea "github.com/charmbracelet/bubbletea"
)

type smartSpec struct {
	kind  string // "age" | "keep" | "re"
	days  int
	keep  int
	reRaw string
	scope string // "current" | "all"
}

func parseSmartSpec(input string) (smartSpec, error) {
	fields := strings.Fields(strings.TrimSpace(input))
	if len(fields) == 0 {
		return smartSpec{}, fmt.Errorf("vacio")
	}
	spec := smartSpec{scope: "current"}
	for _, f := range fields {
		switch {
		case strings.HasPrefix(f, "scope="):
			spec.scope = strings.TrimSpace(strings.TrimPrefix(f, "scope="))
		case strings.HasPrefix(f, "age>"):
			if spec.kind != "" {
				return smartSpec{}, fmt.Errorf("solo 1 criterio")
			}
			n, err := strconv.Atoi(strings.TrimPrefix(f, "age>"))
			if err != nil || n <= 0 {
				return smartSpec{}, fmt.Errorf("age> debe ser un numero > 0")
			}
			spec.kind = "age"
			spec.days = n
		case strings.HasPrefix(f, "keep="):
			if spec.kind != "" {
				return smartSpec{}, fmt.Errorf("solo 1 criterio")
			}
			n, err := strconv.Atoi(strings.TrimPrefix(f, "keep="))
			if err != nil || n < 0 {
				return smartSpec{}, fmt.Errorf("keep= debe ser un numero >= 0")
			}
			spec.kind = "keep"
			spec.keep = n
		case strings.HasPrefix(f, "re="):
			if spec.kind != "" {
				return smartSpec{}, fmt.Errorf("solo 1 criterio")
			}
			spec.kind = "re"
			spec.reRaw = strings.TrimPrefix(f, "re=")
			if strings.TrimSpace(spec.reRaw) == "" {
				return smartSpec{}, fmt.Errorf("re= vacio")
			}
		default:
			return smartSpec{}, fmt.Errorf("token no reconocido: %s", f)
		}
	}
	if spec.kind == "" {
		return smartSpec{}, fmt.Errorf("falta criterio: age> | keep= | re=")
	}
	switch spec.scope {
	case "current", "all", "filtered":
		if spec.scope == "filtered" {
			spec.scope = "all"
		}
	default:
		return smartSpec{}, fmt.Errorf("scope invalido: %s", spec.scope)
	}
	return spec, nil
}

func parseAQLTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" || value == "?" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z0700",
		"2006-01-02T15:04:05Z0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func smartMarkCmd(
	client *artifactory.Client,
	repo string,
	basePath string,
	components []string,
	existing map[string][]artifactory.FolderEntry,
	spec smartSpec,
) tea.Cmd {
	repo = strings.TrimSpace(repo)
	basePath = strings.Trim(strings.TrimSpace(basePath), "/")
	components = append([]string(nil), components...)
	existing = copyVersionsMap(existing)

	return func() tea.Msg {
		if client == nil {
			return smartMarkDoneMsg{repo: repo, basePath: basePath, err: fmt.Errorf("cliente nil")}
		}

		var re *regexp.Regexp
		if spec.kind == "re" {
			compiled, err := regexp.Compile(spec.reRaw)
			if err != nil {
				return smartMarkDoneMsg{repo: repo, basePath: basePath, err: err}
			}
			re = compiled
		}

		ctx := context.Background()

		type result struct {
			component string
			versions  []artifactory.FolderEntry
			fetched   bool
			err       error
		}

		loaded := map[string][]artifactory.FolderEntry{}
		add := []versionKey{}
		failed := 0
		skipped := 0
		var firstErr error

		// Concurrency-limited fetch for scope=all.
		workers := 1
		if len(components) > 6 {
			workers = 6
		} else if len(components) > 0 {
			workers = len(components)
		}

		jobs := make(chan string)
		results := make(chan result)

		worker := func() {
			for c := range jobs {
				if vs, ok := existing[c]; ok {
					results <- result{component: c, versions: vs, fetched: false, err: nil}
					continue
				}
				path := joinPath(basePath, c)
				vs, err := client.ListFoldersMeta(ctx, repo, path, 2000)
				results <- result{component: c, versions: vs, fetched: true, err: err}
			}
		}

		for i := 0; i < workers; i++ {
			go worker()
		}

		go func() {
			for _, c := range components {
				jobs <- c
			}
			close(jobs)
		}()

		for i := 0; i < len(components); i++ {
			res := <-results
			if res.err != nil {
				failed++
				if firstErr == nil {
					firstErr = res.err
				}
				continue
			}
			if res.fetched {
				loaded[res.component] = res.versions
			}
			switch spec.kind {
			case "re":
				for _, v := range res.versions {
					if re.MatchString(v.Name) {
						add = append(add, versionKey{component: res.component, version: v.Name})
					}
				}
			case "age":
				threshold := time.Now().Add(-time.Duration(spec.days) * 24 * time.Hour)
				for _, v := range res.versions {
					tm, ok := parseAQLTime(v.Modified)
					if !ok {
						skipped++
						continue
					}
					if tm.Before(threshold) {
						add = append(add, versionKey{component: res.component, version: v.Name})
					}
				}
			case "keep":
				known := make([]struct {
					name string
					t    time.Time
				}, 0, len(res.versions))
				for _, v := range res.versions {
					tm, ok := parseAQLTime(v.Modified)
					if !ok {
						skipped++
						continue
					}
					known = append(known, struct {
						name string
						t    time.Time
					}{name: v.Name, t: tm})
				}
				sort.Slice(known, func(i, j int) bool { return known[i].t.After(known[j].t) })
				keepSet := map[string]bool{}
				for i := 0; i < len(known) && i < spec.keep; i++ {
					keepSet[known[i].name] = true
				}
				for _, item := range known {
					if keepSet[item.name] {
						continue
					}
					add = append(add, versionKey{component: res.component, version: item.name})
				}
			}
		}

		// Stable order for display and bulk preview.
		sort.Slice(add, func(i, j int) bool {
			if add[i].component == add[j].component {
				return add[i].version < add[j].version
			}
			return add[i].component < add[j].component
		})

		return smartMarkDoneMsg{
			repo:     repo,
			basePath: basePath,
			add:      add,
			loaded:   loaded,
			failed:   failed,
			skipped:  skipped,
			err:      firstErr,
		}
	}
}

func copyVersionsMap(in map[string][]artifactory.FolderEntry) map[string][]artifactory.FolderEntry {
	out := make(map[string][]artifactory.FolderEntry, len(in))
	for k, v := range in {
		if v == nil {
			continue
		}
		cpy := append([]artifactory.FolderEntry(nil), v...)
		out[k] = cpy
	}
	return out
}
