package artifactory

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Repository struct {
	Key  string
	Type string
}

type ArtifactSearchResult struct {
	Repo     string
	Path     string
	Name     string
	Created  string
	Modified string
}

type ArtifactFile struct {
	Name     string
	Size     int64
	Created  string
	Modified string
}

type aqlRange struct {
	StartPos int `json:"start_pos"`
	EndPos   int `json:"end_pos"`
	Total    int `json:"total"`
}

type aqlItem struct {
	Repo     string `json:"repo"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	Created  string `json:"created"`
	Modified string `json:"modified"`
}

type aqlSearchResponse struct {
	Results []aqlItem `json:"results"`
	Range   aqlRange  `json:"range"`
}

type FolderEntry struct {
	Name     string
	Created  string
	Modified string
}

type Client struct {
	baseURL    string
	authHeader string
	httpClient *http.Client
	logger     *slog.Logger
}

func NewClient(baseURL, username, token string, timeout time.Duration, logger *slog.Logger) *Client {
	baseURL = strings.TrimRight(baseURL, "/")
	credentials := []byte(username + ":" + token)
	authHeader := "Basic " + base64.StdEncoding.EncodeToString(credentials)
	return &Client{
		baseURL:    baseURL,
		authHeader: authHeader,
		httpClient: &http.Client{Timeout: timeout},
		logger:     logger,
	}
}

func (c *Client) BaseURL() string {
	return c.baseURL
}

func (c *Client) ArtifactURL(repo, path string) string {
	repo = strings.TrimSpace(repo)
	path = strings.Trim(path, "/")
	full := strings.Trim(repo+"/"+path, "/")
	quoted := quotePathPreserveSlashes(full)
	if quoted == "" {
		return c.baseURL + "/"
	}
	return c.baseURL + "/" + quoted
}

func quotePathPreserveSlashes(p string) string {
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	segs := strings.Split(p, "/")
	for i := range segs {
		segs[i] = url.PathEscape(segs[i])
	}
	return strings.Join(segs, "/")
}

func (c *Client) doJSON(ctx context.Context, req *http.Request, out any) error {
	req = req.WithContext(ctx)
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")

	c.logger.Debug("http request", "method", req.Method, "url", req.URL.String())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("no se pudo conectar a Artifactory: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("error leyendo respuesta: %w", err)
	}
	c.logger.Debug("http response", "method", req.Method, "url", req.URL.String(), "status", resp.StatusCode, "bytes", len(body))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(body)
		if len(snippet) > 500 {
			snippet = snippet[:500]
		}
		return fmt.Errorf("HTTP %d en %s: %s", resp.StatusCode, req.URL.String(), snippet)
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("respuesta JSON invalida: %w", err)
	}
	return nil
}

func (c *Client) doText(ctx context.Context, req *http.Request) ([]byte, error) {
	req = req.WithContext(ctx)
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")

	c.logger.Debug("http request", "method", req.Method, "url", req.URL.String())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo conectar a Artifactory: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error leyendo respuesta: %w", err)
	}
	c.logger.Debug("http response", "method", req.Method, "url", req.URL.String(), "status", resp.StatusCode, "bytes", len(body))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(body)
		if len(snippet) > 500 {
			snippet = snippet[:500]
		}
		return nil, fmt.Errorf("HTTP %d en %s %s: %s", resp.StatusCode, req.Method, req.URL.String(), snippet)
	}
	return body, nil
}

func (c *Client) ListRepositories(ctx context.Context) ([]Repository, error) {
	u := c.baseURL + "/api/repositories"
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	var raw []struct {
		Key  string `json:"key"`
		Type string `json:"type"`
	}
	if err := c.doJSON(ctx, req, &raw); err != nil {
		return nil, err
	}

	repos := make([]Repository, 0, len(raw))
	for _, item := range raw {
		if item.Key == "" {
			continue
		}
		t := item.Type
		if t == "" {
			t = "?"
		}
		repos = append(repos, Repository{Key: item.Key, Type: t})
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Key < repos[j].Key })
	return repos, nil
}

type storageChild struct {
	URI          string `json:"uri"`
	Folder       bool   `json:"folder"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
}

func (c *Client) listChildren(ctx context.Context, repo, path string) ([]storageChild, error) {
	quoted := quotePathPreserveSlashes(path)
	u := fmt.Sprintf("%s/api/storage/%s", c.baseURL, repo)
	if quoted != "" {
		u += "/" + quoted
	}
	u += "?list&deep=0&listFolders=1&mdTimestamps=1"

	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	var raw struct {
		Children []storageChild `json:"children"`
		Files    []storageChild `json:"files"`
	}
	if err := c.doJSON(ctx, req, &raw); err != nil {
		return nil, err
	}
	if len(raw.Children) > 0 {
		return raw.Children, nil
	}
	return raw.Files, nil
}

func (c *Client) ListFolders(ctx context.Context, repo, basePath string) ([]string, error) {
	children, err := c.listChildren(ctx, repo, basePath)
	if err != nil {
		return nil, err
	}
	folders := make([]string, 0, len(children))
	for _, child := range children {
		if !child.Folder {
			continue
		}
		name := strings.TrimPrefix(child.URI, "/")
		if name == "" {
			continue
		}
		folders = append(folders, name)
	}
	sort.Strings(folders)
	return folders, nil
}

func (c *Client) ListFoldersReverse(ctx context.Context, repo, basePath string) ([]string, error) {
	folders, err := c.ListFolders(ctx, repo, basePath)
	if err != nil {
		return nil, err
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i] > folders[j] })
	return folders, nil
}

func (c *Client) ListFoldersMeta(ctx context.Context, repo, basePath string, limit int) ([]FolderEntry, error) {
	repo = strings.TrimSpace(repo)
	basePath = strings.Trim(strings.TrimSpace(basePath), "/")
	if repo == "" {
		return nil, fmt.Errorf("repo vacio")
	}
	if limit <= 0 {
		limit = 2000
	}
	aqlPath := basePath
	if aqlPath == "" {
		aqlPath = "."
	}

	criteria := map[string]any{
		"repo": map[string]any{"$eq": repo},
		"path": map[string]any{"$eq": aqlPath},
		"type": "folder",
	}

	query := fmt.Sprintf(
		`items.find(%s).include("repo","path","name","created","modified").sort({"$desc":["modified"]}).limit(%d)`,
		mustJSON(criteria),
		limit,
	)
	results, err := c.searchAQL(ctx, query)
	if err != nil {
		return nil, err
	}

	out := make([]FolderEntry, 0, len(results))
	for _, r := range results {
		if strings.TrimSpace(r.Name) == "" {
			continue
		}
		out = append(out, FolderEntry{Name: r.Name, Created: r.Created, Modified: r.Modified})
	}
	return out, nil
}

func (c *Client) FindFolder(ctx context.Context, repo, basePath, name string) (FolderEntry, bool, error) {
	repo = strings.TrimSpace(repo)
	basePath = strings.Trim(strings.TrimSpace(basePath), "/")
	name = strings.TrimSpace(name)
	if repo == "" {
		return FolderEntry{}, false, fmt.Errorf("repo vacio")
	}
	if name == "" {
		return FolderEntry{}, false, fmt.Errorf("nombre vacio")
	}

	aqlPath := basePath
	if aqlPath == "" {
		aqlPath = "."
	}

	criteria := map[string]any{
		"repo": map[string]any{"$eq": repo},
		"path": map[string]any{"$eq": aqlPath},
		"type": "folder",
		"name": map[string]any{"$eq": name},
	}

	query := fmt.Sprintf(
		`items.find(%s).include("repo","path","name","created","modified").limit(1)`,
		mustJSON(criteria),
	)
	results, err := c.searchAQL(ctx, query)
	if err != nil {
		return FolderEntry{}, false, err
	}
	if len(results) == 0 {
		return FolderEntry{}, false, nil
	}

	item := results[0]
	return FolderEntry{
		Name:     item.Name,
		Created:  item.Created,
		Modified: item.Modified,
	}, true, nil
}

func (c *Client) SearchArtifacts(ctx context.Context, repo, pathFilter string, limit int) ([]ArtifactSearchResult, error) {
	andCriteria := []any{
		map[string]any{"repo": map[string]any{"$eq": repo}},
		map[string]any{"type": "file"},
	}
	trimmed := strings.TrimSpace(pathFilter)
	if trimmed != "" {
		terms := strings.Fields(trimmed)
		if len(terms) <= 1 {
			andCriteria = append(andCriteria, map[string]any{
				"$or": []any{
					map[string]any{"path": map[string]any{"$match": "*" + trimmed + "*"}},
					map[string]any{"name": map[string]any{"$match": "*" + trimmed + "*"}},
				},
			})
		} else {
			for _, term := range terms {
				andCriteria = append(andCriteria, map[string]any{
					"$or": []any{
						map[string]any{"path": map[string]any{"$match": "*" + term + "*"}},
						map[string]any{"name": map[string]any{"$match": "*" + term + "*"}},
					},
				})
			}
		}
	}
	criteria := map[string]any{"$and": andCriteria}

	if limit <= 0 {
		// Fetch all pages. Some Artifactory instances cap/rewrite "range.total",
		// so we do not rely on it to stop pagination.
		pageSize := 1000
		offset := 0
		out := make([]ArtifactSearchResult, 0, pageSize)
		seen := make(map[string]struct{}, pageSize)
		const maxPages = 10000
		for pageNum := 0; pageNum < maxPages; pageNum++ {
			query := fmt.Sprintf(
				`items.find(%s).include("repo","path","name","size","created","modified").sort({"$desc":["modified"]}).offset(%d).limit(%d)`,
				mustJSON(criteria),
				offset,
				pageSize,
			)
			page, total, err := c.searchAQLPage(ctx, query)
			if err != nil {
				return nil, err
			}
			if len(page) == 0 {
				break
			}

			added := 0
			for _, item := range page {
				key := strings.TrimSpace(item.Repo) + "|" + strings.Trim(strings.TrimSpace(item.Path), "/") + "|" + strings.TrimSpace(item.Name)
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				out = append(out, item)
				added++
			}

			// If offset is ignored by the server and pages repeat, avoid infinite loop.
			if added == 0 {
				c.logger.Warn("aql paging stopped: page without new results", "repo", repo, "path_filter", trimmed, "offset", offset, "page_len", len(page), "reported_total", total)
				break
			}
			offset += len(page)
		}
		return out, nil
	}

	query := fmt.Sprintf(
		`items.find(%s).include("repo","path","name","size","created","modified").sort({"$desc":["modified"]}).limit(%d)`,
		mustJSON(criteria),
		limit,
	)
	return c.searchAQL(ctx, query)
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (c *Client) searchAQL(ctx context.Context, query string) ([]ArtifactSearchResult, error) {
	results, _, err := c.searchAQLPage(ctx, query)
	return results, err
}

func (c *Client) searchAQLPage(ctx context.Context, query string) ([]ArtifactSearchResult, int, error) {
	snippet := query
	if len(snippet) > 2000 {
		snippet = snippet[:2000] + "..."
	}
	c.logger.Debug("aql query", "query", snippet)

	u := c.baseURL + "/api/search/aql"
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewBufferString(query))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "text/plain")

	body, err := c.doText(ctx, req)
	if err != nil {
		return nil, 0, err
	}

	var raw aqlSearchResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, 0, fmt.Errorf("respuesta AQL invalida: %w", err)
	}

	results := make([]ArtifactSearchResult, 0, len(raw.Results))
	for _, item := range raw.Results {
		results = append(results, ArtifactSearchResult{
			Repo:     item.Repo,
			Path:     item.Path,
			Name:     item.Name,
			Created:  item.Created,
			Modified: item.Modified,
		})
	}
	return results, raw.Range.Total, nil
}

func (c *Client) ListFiles(ctx context.Context, repo, versionPath string) ([]ArtifactFile, error) {
	versionPath = strings.Trim(versionPath, "/")
	if versionPath == "" {
		// Artifactory AQL root is "."
		versionPath = "."
	}
	criteria := map[string]any{
		"repo": map[string]any{"$eq": repo},
		"path": map[string]any{"$eq": versionPath},
		"type": "file",
	}
	query := fmt.Sprintf(
		`items.find(%s).include("repo","path","name","size","created","modified").sort({"$asc":["name"]}).limit(2000)`,
		mustJSON(criteria),
	)
	u := c.baseURL + "/api/search/aql"
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewBufferString(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain")

	body, err := c.doText(ctx, req)
	if err == nil {
		var raw struct {
			Results []struct {
				Name     string `json:"name"`
				Size     int64  `json:"size"`
				Created  string `json:"created"`
				Modified string `json:"modified"`
			} `json:"results"`
		}
		if jsonErr := json.Unmarshal(body, &raw); jsonErr == nil {
			files := make([]ArtifactFile, 0, len(raw.Results))
			for _, item := range raw.Results {
				files = append(files, ArtifactFile{
					Name:     item.Name,
					Size:     item.Size,
					Created:  item.Created,
					Modified: item.Modified,
				})
			}
			if len(files) > 0 {
				return files, nil
			}
		}
	}

	c.logger.Debug("AQL sin resultados o fallo, usando fallback storage", "repo", repo, "path", versionPath, "err", err)
	children, storageErr := c.listChildren(ctx, repo, versionPath)
	if storageErr != nil {
		if err != nil {
			return nil, err
		}
		return nil, storageErr
	}

	files := make([]ArtifactFile, 0, len(children))
	for _, child := range children {
		if child.Folder {
			continue
		}
		name := strings.TrimPrefix(child.URI, "/")
		files = append(files, ArtifactFile{
			Name:     name,
			Size:     child.Size,
			Created:  "?",
			Modified: child.LastModified,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func (c *Client) DeletePath(ctx context.Context, repo, path string) error {
	deletePath := strings.Trim(repo+"/"+strings.Trim(path, "/"), "/")
	quoted := quotePathPreserveSlashes(deletePath)
	u := c.baseURL + "/" + quoted + "/"

	req, err := http.NewRequest(http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	req = req.WithContext(ctx)
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")

	c.logger.Warn("http delete", "url", u)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("no se pudo borrar: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := string(body)
		if len(snippet) > 500 {
			snippet = snippet[:500]
		}
		return fmt.Errorf("HTTP %d en DELETE %s: %s", resp.StatusCode, u, snippet)
	}
	return nil
}

func (c *Client) DeleteVersion(ctx context.Context, repo, basePath, component, version string) error {
	target := strings.TrimSuffix(strings.Trim(strings.Trim(basePath, "/")+"/"+component+"/"+version, "/"), "/")
	if target == "" {
		target = component + "/" + version
	}
	return c.DeletePath(ctx, repo, target)
}

func (c *Client) DeleteComponent(ctx context.Context, repo, basePath, component string) error {
	target := strings.TrimSuffix(strings.Trim(strings.Trim(basePath, "/")+"/"+component, "/"), "/")
	if target == "" {
		target = component
	}
	return c.DeletePath(ctx, repo, target)
}
