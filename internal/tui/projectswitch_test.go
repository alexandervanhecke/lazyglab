package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexandervanhecke/lazyglab/internal/gitlab"
	"github.com/alexandervanhecke/lazyglab/internal/tui/views"
)

func TestProjectSwitch_LeavesAnOpenLogForThePipelineList(t *testing.T) {
	a := NewApp(Options{
		Clients:      map[string]*gitlab.Client{"gitlab.example.com": nil},
		HostNames:    []string{"gitlab.example.com"},
		DetectedHost: "gitlab.example.com",
		ViewIDs:      []views.ViewID{views.ViewPipelines, views.ViewMRs},
	})
	a.width, a.height = 120, 40
	a.ctx.Project = &gitlab.Project{ID: 1, PathWithNamespace: "group/a"}

	// Project A: a pipeline, its jobs, a job's log.
	pv := a.views[views.ViewPipelines]
	pv.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	pv.Update(views.PipelinesLoadedMsg{Pipelines: []gitlab.Pipeline{{ID: 722175, Status: "failed"}}})
	pv.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	pv.Update(views.JobsLoadedMsg{Jobs: []gitlab.Job{{ID: 1, Name: "build", Stage: "build"}}})
	pv.Update(views.JobTraceLoadedMsg{Trace: "a log line from project A"})
	if body := pv.Body(120, 36); !strings.Contains(body, "Log: build") {
		t.Fatalf("setup: the log should be open, got:\n%s", body)
	}

	a.Update(views.ProjectSelectedMsg{Project: gitlab.Project{ID: 2, PathWithNamespace: "group/b"}})

	body := pv.Body(120, 36)
	if strings.Contains(body, "Log:") || strings.Contains(body, "Jobs (#") || strings.Contains(body, "722175") {
		t.Errorf("project A's pipeline is still on screen after switching to B:\n%s", body)
	}

	// A reply for A's jobs that arrives after the switch must not reopen them.
	pv.Update(views.JobsLoadedMsg{Jobs: []gitlab.Job{{ID: 1, Name: "build", Stage: "build"}}})
	if body := pv.Body(120, 36); strings.Contains(body, "Jobs (#") {
		t.Errorf("a late reply for project A reopened its jobs:\n%s", body)
	}
}

func TestBranchSwitch_LeavesAnOpenLogForThePipelineList(t *testing.T) {
	a := NewApp(Options{
		Clients:      map[string]*gitlab.Client{"gitlab.example.com": nil},
		HostNames:    []string{"gitlab.example.com"},
		DetectedHost: "gitlab.example.com",
		ViewIDs:      []views.ViewID{views.ViewPipelines},
	})
	a.width, a.height = 120, 40
	a.ctx.Project = &gitlab.Project{ID: 1, PathWithNamespace: "group/a"}

	pv := a.views[views.ViewPipelines]
	pv.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	pv.Update(views.PipelinesLoadedMsg{Pipelines: []gitlab.Pipeline{{ID: 722175, Status: "failed"}}})
	pv.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	pv.Update(views.JobsLoadedMsg{Jobs: []gitlab.Job{{ID: 1, Name: "build", Stage: "build"}}})
	pv.Update(views.JobTraceLoadedMsg{Trace: "a log line on main"})

	a.Update(views.BranchSelectedMsg{Branch: gitlab.Branch{Name: "feature"}})

	if body := pv.Body(120, 36); strings.Contains(body, "Log:") || strings.Contains(body, "Jobs (#") {
		t.Errorf("the log of a pipeline on main is still open after switching branch:\n%s", body)
	}
}
