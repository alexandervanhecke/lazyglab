package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/alexandervanhecke/lazyglab/internal/gitlab"
	"github.com/alexandervanhecke/lazyglab/internal/tui/views"
)

// fakeMRServer answers the create call the way GitLab does, recording what it was sent;
// with conflict set it refuses as GitLab does for a branch that already has an open MR.
type fakeMRServer struct {
	mu       sync.Mutex
	conflict bool
	got      map[string]any
}

func (f *fakeMRServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		_, _ = w.Write([]byte(`[]`))
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = json.NewDecoder(r.Body).Decode(&f.got)
	if f.conflict {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":["Another open merge request already exists for this source branch: !5"]}`))
		return
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"iid": 9, "title": "feat: x", "source_branch": "feat/x", "target_branch": "develop"}`))
}

// newMRTestApp is a shell on the merge requests tab of a project whose default branch is
// main, talking to srv.
func newMRTestApp(t *testing.T, srv *httptest.Server) *App {
	t.Helper()
	client, err := gitlab.NewClient("t", srv.URL+"/api/v4", "gitlab.example.com")
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp(Options{
		Clients:      map[string]*gitlab.Client{"gitlab.example.com": client},
		HostNames:    []string{"gitlab.example.com"},
		DetectedHost: "gitlab.example.com",
		ViewIDs:      []views.ViewID{views.ViewMRs},
	})
	a.width, a.height = 100, 40
	a.ctx.Project = &gitlab.Project{ID: 1, DefaultBranch: "main"}
	a.branches = []gitlab.Branch{
		{Name: "main", Default: true},
		{Name: "develop"},
		{Name: "feat/x", CommitTitle: "feat: x"},
	}
	return a
}

// pickContextBranch does what "b" then Enter does.
func pickContextBranch(a *App, name string) {
	for _, b := range a.branches {
		if b.Name == name {
			a.Update(views.BranchSelectedMsg{Branch: b})
		}
	}
}

// pressN presses n on the list and delivers the message it asks for.
func pressN(t *testing.T, a *App) {
	t.Helper()
	cmd := press(a, "n")
	if cmd == nil {
		t.Fatal("n returned no command")
	}
	a.Update(cmd())
}

func TestCreateMR_needsABranchOtherThanTheDefault(t *testing.T) {
	srv := httptest.NewServer(&fakeMRServer{})
	defer srv.Close()
	a := newMRTestApp(t, srv)

	pressN(t, a)
	if a.overlay != overlayNone || !strings.Contains(a.statusText, "with b") {
		t.Fatalf("no branch picked: overlay %v, status %q; want no form and a pointer to b", a.overlay, a.statusText)
	}

	pickContextBranch(a, "main")
	pressN(t, a)
	if a.overlay != overlayNone {
		t.Fatal("the default branch has nothing to merge into itself; want no form")
	}
}

func TestCreateMR_formIsFilledFromTheBranchAndProject(t *testing.T) {
	srv := httptest.NewServer(&fakeMRServer{})
	defer srv.Close()
	a := newMRTestApp(t, srv)
	pickContextBranch(a, "feat/x")

	pressN(t, a)
	if a.overlay != overlayCreateMR {
		t.Fatalf("overlay = %v, want the form", a.overlay)
	}
	f := a.createMR
	if f.source != "feat/x" || f.target != "main" || f.title != "feat: x" {
		t.Errorf("form = %s → %s %q, want feat/x → main \"feat: x\"", f.source, f.target, f.title)
	}
	box := a.renderCreateMR()
	for _, want := range []string{"New Merge Request", "feat/x", "main", "feat: x"} {
		if !strings.Contains(box, want) {
			t.Errorf("form does not show %q", want)
		}
	}
}

func TestCreateMR_targetFromTheBranchListThenCreate(t *testing.T) {
	fake := &fakeMRServer{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	a := newMRTestApp(t, srv)
	pickContextBranch(a, "feat/x")
	pressN(t, a)

	// Retitle: clear, then type.
	press(a, "ctrl+u")
	for _, k := range "feat: y" {
		press(a, string(k))
	}

	// Target row, Enter opens the branch list on the current target.
	press(a, "tab")
	press(a, "enter")
	if a.overlay != overlayBranch || !a.branchPickTarget {
		t.Fatalf("overlay = %v, want the branch list choosing the target", a.overlay)
	}
	if a.branches[a.branchCursor].Name != "main" {
		t.Errorf("list opened on %q, want the current target", a.branches[a.branchCursor].Name)
	}
	press(a, "j")
	press(a, "enter")
	if a.overlay != overlayCreateMR || a.createMR.target != "develop" {
		t.Fatalf("after picking: overlay %v target %q, want the form with develop", a.overlay, a.createMR.target)
	}
	if a.ctx.Branch.Name != "feat/x" {
		t.Errorf("picking the target moved the context branch to %q", a.ctx.Branch.Name)
	}

	cmd := press(a, "enter")
	if cmd == nil || !a.createMR.busy {
		t.Fatal("Enter on the title did not submit")
	}
	a.Update(cmd())

	if a.overlay != overlayNone || a.createMR != nil {
		t.Errorf("form still open after success")
	}
	if !strings.Contains(a.statusText, "Created !9") {
		t.Errorf("status = %q, want it to name the new merge request", a.statusText)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.got["source_branch"] != "feat/x" || fake.got["target_branch"] != "develop" || fake.got["title"] != "feat: y" {
		t.Errorf("GitLab was sent %v", fake.got)
	}
}

func TestCreateMR_escFromTargetListReturnsToTheForm(t *testing.T) {
	srv := httptest.NewServer(&fakeMRServer{})
	defer srv.Close()
	a := newMRTestApp(t, srv)
	pickContextBranch(a, "feat/x")
	pressN(t, a)

	press(a, "tab")
	press(a, "enter")
	press(a, "esc")
	if a.overlay != overlayCreateMR || a.createMR.target != "main" {
		t.Fatalf("overlay = %v, target %q; want the form, target unchanged", a.overlay, a.createMR.target)
	}
	press(a, "esc")
	if a.overlay != overlayNone || a.createMR != nil {
		t.Fatal("Esc on the form did not close it")
	}
}

func TestCreateMR_refusalStaysInTheForm(t *testing.T) {
	srv := httptest.NewServer(&fakeMRServer{conflict: true})
	defer srv.Close()
	a := newMRTestApp(t, srv)
	pickContextBranch(a, "feat/x")
	pressN(t, a)

	a.Update(press(a, "enter")())
	if a.overlay != overlayCreateMR || a.createMR.busy {
		t.Fatalf("overlay = %v busy %v; want the form open and ready again", a.overlay, a.createMR.busy)
	}
	if !strings.Contains(a.createMR.err, "already exists") || !strings.Contains(a.createMR.err, "!5") {
		t.Errorf("err = %q, want GitLab's sentence naming the existing MR", a.createMR.err)
	}
}

func TestCreateMR_emptyTitleIsNotSent(t *testing.T) {
	srv := httptest.NewServer(&fakeMRServer{})
	defer srv.Close()
	a := newMRTestApp(t, srv)
	pickContextBranch(a, "feat/x")
	pressN(t, a)

	press(a, "ctrl+u")
	if cmd := press(a, "enter"); cmd != nil {
		t.Fatal("an empty title was submitted")
	}
	if a.createMR.err == "" {
		t.Error("no reason given for not submitting")
	}
}
