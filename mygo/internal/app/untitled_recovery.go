package app

type savedUntitled struct {
	Number   int    `json:"number"`
	Text     string `json:"text,omitempty"`
	EOL      string `json:"eol,omitempty"`
	Language string `json:"language,omitempty"`
}

type untitledBudget struct {
	count int
	bytes int
}

func (budget *untitledBudget) take(size int) bool {
	if budget.count >= draftMaxFiles || size > draftMaxBytes-budget.bytes {
		return false
	}
	budget.count++
	budget.bytes += size
	return true
}

func (a *App) recoverableUntitled() map[*ideTab]bool {
	var budget untitledBudget
	var keep map[*ideTab]bool
	for pane := int8(0); pane <= 1; pane++ {
		if pane == 1 && a.ide.splitDir == 0 {
			break
		}
		for _, tab := range a.ide.paneTabs(pane) {
			if !tab.isUntitled() || tab.buf == nil || !budget.take(tab.buf.Len()) {
				continue
			}
			if keep == nil {
				keep = map[*ideTab]bool{}
			}
			keep[tab] = true
		}
	}
	return keep
}

func (tab *ideTab) captureUntitled() *savedUntitled {
	draft := tab.untitled
	if version := tab.buf.Version(); version != draft.snapshotVersion {
		draft.snapshotText, draft.snapshotVersion = tab.buf.String(), version
	}
	return &savedUntitled{Number: draft.number, Text: draft.snapshotText, EOL: tab.eolNow(), Language: tab.langPick}
}

func (d *ide) restoreUntitled(saved savedTab) *ideTab {
	draft := saved.Untitled
	tab := d.untitledTab(draft.Number)
	tab.langPick = draft.Language
	d.initFileText(tab, draft.Text, fileEncoding{name: saved.Encoding})
	tab.saved, tab.eolDisk = "", eolLF
	switch draft.EOL {
	case eolLF, eolCR, eolCRLF:
		tab.eol = draft.EOL
	}
	tab.eolManual = tab.eolNow() != tab.eolSaved()
	tab.draftRecovered = tab.hasEdits()
	tab.untitled.snapshotText, tab.untitled.snapshotVersion = draft.Text, tab.buf.Version()
	return tab
}
