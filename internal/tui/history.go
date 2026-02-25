package tui

import "strings"

func normalizePath(p string) string {
	return strings.Trim(strings.TrimSpace(p), "/")
}

func (m *Model) initHistory() {
	p := normalizePath(m.basePath)
	m.pathHistory = []string{p}
	m.pathHistoryIdx = 0
}

func (m *Model) pushHistory(path string) {
	p := normalizePath(path)
	if len(m.pathHistory) == 0 {
		m.pathHistory = []string{p}
		m.pathHistoryIdx = 0
		return
	}
	if m.pathHistoryIdx < 0 {
		m.pathHistoryIdx = 0
	}
	if m.pathHistoryIdx >= len(m.pathHistory) {
		m.pathHistoryIdx = len(m.pathHistory) - 1
	}
	if m.pathHistory[m.pathHistoryIdx] == p {
		return
	}
	if m.pathHistoryIdx < len(m.pathHistory)-1 {
		m.pathHistory = m.pathHistory[:m.pathHistoryIdx+1]
	}
	m.pathHistory = append(m.pathHistory, p)
	m.pathHistoryIdx = len(m.pathHistory) - 1
}

func (m *Model) canBack() bool {
	return m.pathHistoryIdx > 0 && len(m.pathHistory) > 0
}

func (m *Model) canForward() bool {
	return len(m.pathHistory) > 0 && m.pathHistoryIdx >= 0 && m.pathHistoryIdx < len(m.pathHistory)-1
}
