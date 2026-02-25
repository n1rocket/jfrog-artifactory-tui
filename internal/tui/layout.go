package tui

func (m Model) homePanelHeight() int {
	// Home view uses:
	// - 3 lines top (title/help/blank)
	// - 3 lines bottom (detail/status/actions or prompt)
	panelH := m.height - 6
	if panelH < 5 {
		panelH = 5
	}
	return panelH
}

func (m Model) homeListVisibleRows() int {
	rows := m.homePanelHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) browserPanelHeight() int {
	// Browser view uses:
	// - 3 lines top
	// - 3 lines bottom (detail + status + actions/prompt)
	panelH := m.height - 6
	if panelH < 7 {
		panelH = 7
	}
	return panelH
}

func (m Model) browserComponentsVisibleRows() int {
	rows := m.browserPanelHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) browserVersionsBoxHeight() int {
	panelH := m.browserPanelHeight()
	topH := panelH/2 + 1
	if topH < 3 {
		topH = 3
	}
	return topH
}

func (m Model) browserVersionsVisibleRows() int {
	rows := m.browserVersionsBoxHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) browserFilesBoxHeight() int {
	panelH := m.browserPanelHeight()
	topH := m.browserVersionsBoxHeight()
	bottomH := panelH - topH
	if bottomH < 3 {
		bottomH = 3
	}
	return bottomH
}

func (m Model) browserFilesVisibleRows() int {
	rows := m.browserFilesBoxHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}

func adjustScroll(scroll *int, selected, total, visibleRows int) {
	if visibleRows <= 0 || total <= visibleRows {
		*scroll = 0
		return
	}
	if selected < *scroll {
		*scroll = selected
	} else if selected >= *scroll+visibleRows {
		*scroll = selected - visibleRows + 1
	}
	maxScroll := total - visibleRows
	if *scroll > maxScroll {
		*scroll = maxScroll
	}
	if *scroll < 0 {
		*scroll = 0
	}
}

func (m Model) bulkPreviewPanelHeight() int {
	// Bulk preview uses:
	// - 5 lines top (title/repo/counts/help/blank)
	// - 2 lines bottom (hint + actions/prompt)
	panelH := m.height - 7
	if panelH < 7 {
		panelH = 7
	}
	return panelH
}

func (m Model) bulkPreviewVisibleRows() int {
	rows := m.bulkPreviewPanelHeight() - 2
	if rows < 1 {
		return 1
	}
	return rows
}
