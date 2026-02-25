package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const typeaheadWindow = 900 * time.Millisecond

func typeaheadRune(msg tea.KeyMsg) (rune, bool) {
	if msg.Type != tea.KeyRunes || len(msg.Runes) != 1 {
		return 0, false
	}
	r := msg.Runes[0]
	// Ignore spaces and control-ish runes.
	if r <= 32 {
		return 0, false
	}
	return r, true
}

func (m *Model) appendTypeahead(r rune) string {
	now := time.Now()
	if !m.typeaheadAt.IsZero() && now.Sub(m.typeaheadAt) > typeaheadWindow {
		m.typeahead = ""
	}
	m.typeaheadAt = now
	m.typeahead += string(r)
	return m.typeahead
}

func findPrefixMatch(needle string, items []string) int {
	needle = strings.ToLower(strings.TrimSpace(needle))
	if needle == "" {
		return -1
	}
	for i, it := range items {
		if strings.HasPrefix(strings.ToLower(it), needle) {
			return i
		}
	}
	// Fallback to substring match.
	for i, it := range items {
		if strings.Contains(strings.ToLower(it), needle) {
			return i
		}
	}
	return -1
}
