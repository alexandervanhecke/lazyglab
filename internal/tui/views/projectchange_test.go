package views

import (
	"testing"

	"github.com/alexandervanhecke/lazyglab/internal/gitlab"
)

func TestProjectChanged_EveryViewBackToItsEmptyList(t *testing.T) {
	ctx := &Context{}

	commits := NewCommitsView(ctx)
	commits.setItems([]gitlab.Commit{{ID: "a1"}, {ID: "b2"}})
	commits.cursor = 1
	commits.detail.active = true
	commits.detail.pages["a1"] = commitPage{}

	dash := NewDashboardView(ctx)
	dash.setItems([]gitlab.Commit{{ID: "a1"}})
	dash.detail.active = true
	dash.focus = focusNotes // the README box

	mrs := NewMRsView(ctx)
	mrs.setItems([]gitlab.MergeRequest{{IID: 5}})
	mrs.detail.active = true
	mrs.detail.pages[5] = mrPage{}

	issues := NewIssuesView(ctx)
	issues.setItems([]gitlab.Issue{{IID: 12}})
	issues.search.filter.Query = "flaky"
	issues.detail.active = true
	issues.detail.pages[12] = nil

	for _, v := range []ProjectChanger{commits, dash, mrs, issues} {
		v.ProjectChanged()
	}

	if commits.detail.active || len(commits.items) != 0 || commits.cursor != 0 || len(commits.detail.pages) != 0 {
		t.Errorf("commits kept project A: active=%v items=%d cursor=%d pages=%d",
			commits.detail.active, len(commits.items), commits.cursor, len(commits.detail.pages))
	}
	if dash.detail.active || len(dash.items) != 0 || dash.focus != focusPage {
		t.Errorf("dashboard kept project A: active=%v items=%d focus=%v", dash.detail.active, len(dash.items), dash.focus)
	}
	// A merge request's or an issue's number repeats from one project to the next, so a
	// cached page would show A's !5 when B's !5 is opened.
	if mrs.detail.active || len(mrs.items) != 0 || len(mrs.detail.pages) != 0 {
		t.Errorf("merge requests kept project A: active=%v items=%d pages=%d",
			mrs.detail.active, len(mrs.items), len(mrs.detail.pages))
	}
	if issues.detail.active || len(issues.items) != 0 || len(issues.detail.pages) != 0 || issues.search.filter.Query != "" {
		t.Errorf("issues kept project A: active=%v items=%d pages=%d query=%q",
			issues.detail.active, len(issues.items), len(issues.detail.pages), issues.search.filter.Query)
	}
}
