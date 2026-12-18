package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexandervanhecke/lazyglab/internal/gitlab"
	"github.com/alexandervanhecke/lazyglab/internal/tui/components"
	"github.com/alexandervanhecke/lazyglab/internal/tui/views"
)

// createMRField identifies which row of the new-merge-request form has focus.
type createMRField int

const (
	fieldMRTitle createMRField = iota
	fieldMRTarget
)

// createMRState is the new-merge-request form: the source is the branch picked with
// "b" and stays fixed; the target and the title can be changed.
type createMRState struct {
	source string
	target string
	title  string
	field  createMRField
	// err is GitLab's refusal or a validation failure, shown inline so the form stays open.
	err string
	// busy is true while the request is in flight, so a second Enter cannot submit twice.
	busy bool
}

// createMRDoneMsg carries GitLab's answer to the create request.
type createMRDoneMsg struct {
	mr  *gitlab.MergeRequest
	err error
}

// openCreateMR opens the form for the branch picked with "b", or says why it cannot.
func (a *App) openCreateMR() {
	if a.ctx == nil || a.ctx.Project == nil || a.ctx.Client == nil {
		a.setStatus("Pick a project first (P)", true)
		return
	}
	branch := a.ctx.Branch
	target := a.ctx.Project.DefaultBranch
	if branch == nil || branch.Default || branch.Name == target {
		a.setStatus("Pick the branch to merge with b first", true)
		return
	}
	a.createMR = &createMRState{
		source: branch.Name,
		target: target,
		title:  branch.CommitTitle,
	}
	a.overlay = overlayCreateMR
}

// closeCreateMR drops the form.
func (a *App) closeCreateMR() {
	a.createMR = nil
	a.branchPickTarget = false
	a.overlay = overlayNone
}

// handleCreateMRKey edits the form: typing goes into the title, Tab moves between the
// rows, Enter on the target opens the branch list and Enter on the title submits.
func (a *App) handleCreateMRKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := a.createMR
	if f == nil {
		a.overlay = overlayNone
		return a, nil
	}
	if f.busy {
		return a, nil
	}

	switch msg.String() {
	case KeyEscape:
		a.closeCreateMR()
		a.setStatus("Canceled", false)
		return a, nil
	case KeyTab, KeyShiftTab, KeyUp, KeyDown:
		if f.field == fieldMRTitle {
			f.field = fieldMRTarget
		} else {
			f.field = fieldMRTitle
		}
		return a, nil
	case KeyEnter:
		if f.field == fieldMRTarget {
			return a, a.pickMRTarget()
		}
		return a, a.submitCreateMR()
	}

	if f.field != fieldMRTitle {
		return a, nil
	}
	switch msg.String() {
	case "backspace":
		f.title = components.TrimLastRune(f.title)
		f.err = ""
	case "ctrl+u":
		f.title = ""
		f.err = ""
	default:
		if kp, ok := msg.(tea.KeyPressMsg); ok && kp.Text != "" {
			f.title += kp.Text
			f.err = ""
		}
	}
	return a, nil
}

// pasteIntoCreateMR appends pasted text to the title, on one line.
func (a *App) pasteIntoCreateMR(content string) {
	f := a.createMR
	if f == nil || f.busy || f.field != fieldMRTitle {
		return
	}
	if line := strings.Join(strings.Fields(content), " "); line != "" {
		f.title += line
		f.err = ""
	}
}

// pickMRTarget opens the branch list to choose the target, loading it if "b" has not.
func (a *App) pickMRTarget() tea.Cmd {
	a.branchPickTarget = true
	a.branchFilter.Reset()
	if len(a.branches) == 0 {
		return a.loadBranches()
	}
	a.branchCursor = 0
	for i, b := range a.branches {
		if b.Name == a.createMR.target {
			a.branchCursor = i
			break
		}
	}
	a.overlay = overlayBranch
	return nil
}

// targetPicked puts the branch chosen in the list into the form and goes back to it.
func (a *App) targetPicked(branch string) {
	a.branchPickTarget = false
	if a.createMR == nil {
		a.overlay = overlayNone
		return
	}
	a.createMR.target = branch
	a.createMR.err = ""
	a.createMR.field = fieldMRTitle
	a.overlay = overlayCreateMR
}

// submitCreateMR checks the form and sends it to GitLab off the UI goroutine.
func (a *App) submitCreateMR() tea.Cmd {
	f := a.createMR
	title := strings.TrimSpace(f.title)
	switch {
	case title == "":
		f.err = "A title is required"
		f.field = fieldMRTitle
		return nil
	case f.source == f.target:
		f.err = "Source and target are the same branch"
		f.field = fieldMRTarget
		return nil
	case a.ctx.Client == nil || a.ctx.Project == nil:
		f.err = "No project selected"
		return nil
	}

	f.busy = true
	f.err = ""
	client := a.ctx.Client
	projectID := a.ctx.Project.ID
	source, target := f.source, f.target
	return func() tea.Msg {
		mr, err := client.CreateMergeRequest(projectID, source, target, title)
		return createMRDoneMsg{mr: mr, err: err}
	}
}

// createMRDone closes the form on success and refetches the list, so the new merge
// request is on screen; a refusal stays in the form to be fixed.
func (a *App) createMRDone(msg createMRDoneMsg) tea.Cmd {
	if msg.err != nil {
		if a.createMR != nil {
			a.createMR.busy = false
			a.createMR.err = msg.err.Error()
		}
		return nil
	}
	a.closeCreateMR()
	a.setStatus(fmt.Sprintf("Created !%d: %s → %s", msg.mr.IID, msg.mr.SourceBranch, msg.mr.TargetBranch), false)
	return a.refresh()
}

// renderCreateMR draws the form.
func (a *App) renderCreateMR() string {
	f := a.createMR
	if f == nil {
		return ""
	}

	boxWidth, _ := a.overlayBoxSize()
	if boxWidth < 50 {
		boxWidth = 50
	}
	if boxWidth > a.width-2 {
		boxWidth = a.width - 2
	}
	innerWidth := boxWidth - 4
	if innerWidth < 10 {
		innerWidth = 10
	}

	label := components.HelpDescStyle.Render
	lines := []string{
		label("Source branch"),
		"  " + lipgloss.NewStyle().Bold(true).Render(components.Truncate(f.source, innerWidth-2)),
		"",
		label("Target branch"),
		a.renderReconfigInput(f.target, innerWidth, f.field == fieldMRTarget),
		"",
		label("Title"),
		a.renderReconfigInput(f.title, innerWidth, f.field == fieldMRTitle),
		"",
	}

	switch {
	case f.busy:
		lines = append(lines, components.HelpKeyStyle.Render("Creating…"))
	case f.err != "":
		for _, l := range components.WrapLine(f.err, innerWidth) {
			lines = append(lines, components.ErrorStyle.Render(l))
		}
	case f.field == fieldMRTarget:
		lines = append(lines, hintBar(innerWidth,
			views.KeyHint{Key: "Enter", Desc: "Pick branch"}, views.KeyHint{Key: "Tab", Desc: "Title"},
			views.KeyHint{Key: "Esc", Desc: "Cancel"}))
	default:
		lines = append(lines, hintBar(innerWidth,
			views.KeyHint{Key: "Enter", Desc: "Create"}, views.KeyHint{Key: "Tab", Desc: "Target"},
			views.KeyHint{Key: "Esc", Desc: "Cancel"}))
	}

	return components.RenderBox("New Merge Request", lines, boxWidth, len(lines)+2,
		components.ColorPrimary, components.ColorPrimary)
}
