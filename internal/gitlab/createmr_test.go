package gitlab

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCreateMergeRequest_sendsBranchesAndTitle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/projects/42/merge_requests", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("want POST, got %s", r.Method)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decoding body: %v", err)
		}
		for key, want := range map[string]string{
			"source_branch": "feat/x",
			"target_branch": "main",
			"title":         "feat: x",
		} {
			if body[key] != want {
				t.Errorf("%s = %v, want %q", key, body[key], want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"iid": 7, "title": "feat: x", "source_branch": "feat/x",
			"target_branch": "main", "state": "opened", "web_url": "https://gitlab.com/p/-/merge_requests/7"}`))
	})
	client, srv := setupTestClient(t, mux)
	defer srv.Close()

	mr, err := client.CreateMergeRequest(42, "feat/x", "main", "feat: x")
	if err != nil {
		t.Fatalf("CreateMergeRequest: %v", err)
	}
	if mr.IID != 7 || mr.WebURL != "https://gitlab.com/p/-/merge_requests/7" {
		t.Errorf("got !%d %s, want !7 and its link", mr.IID, mr.WebURL)
	}
}

func TestCreateMergeRequest_existingMRSaysSoInGitLabsWords(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/projects/42/merge_requests", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":["Another open merge request already exists for this source branch: !5"]}`))
	})
	client, srv := setupTestClient(t, mux)
	defer srv.Close()

	_, err := client.CreateMergeRequest(42, "feat/x", "main", "feat: x")
	if err == nil {
		t.Fatal("want an error")
	}
	want := "Another open merge request already exists for this source branch: !5"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestListBranches_keepsHeadCommitTitle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v4/projects/42/repository/branches", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"name": "feat/x", "commit": {"title": "feat: x",
			"committed_date": "2026-01-10T09:00:00Z"}}]`))
	})
	client, srv := setupTestClient(t, mux)
	defer srv.Close()

	branches, err := client.ListBranches(42)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}
	if len(branches) != 1 || branches[0].CommitTitle != "feat: x" {
		t.Errorf("branches = %+v, want one with commit title %q", branches, "feat: x")
	}
	if !strings.Contains(branches[0].LastActivity.String(), "2026-01-10") {
		t.Errorf("LastActivity = %v, want the commit date", branches[0].LastActivity)
	}
}
