package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckTrust(t *testing.T) {
	const fork = `{"repository":{"full_name":"a/b"},"pull_request":{"head":{"repo":{"full_name":"x/b"}}}}`
	const own = `{"repository":{"full_name":"a/b"},"pull_request":{"head":{"repo":{"full_name":"A/b"}}}}`
	cases := []struct {
		name, event, payload, allow string
		blocked                     bool
	}{
		{"fork pull_request has no secrets", "pull_request", fork, "", false},
		{"push", "push", `{}`, "", false},
		{"fork target", "pull_request_target", fork, "false", true},
		{"own target", "pull_request_target", own, "", false},
		{"allowed fork", "pull_request_target", fork, "true", false},
		{"deleted fork", "pull_request_target", `{"repository":{"full_name":"a/b"},"pull_request":{"head":{"repo":null}}}`, "", true},
		{"fork run", "workflow_run", `{"repository":{"full_name":"a/b"},"workflow_run":{"head_repository":{"full_name":"x/b"}}}`, "", true},
		{"own run", "workflow_run", `{"repository":{"full_name":"a/b"},"workflow_run":{"head_repository":{"full_name":"a/b"}}}`, "", false},
		{"comment on pull request", "issue_comment", `{"issue":{"pull_request":{}}}`, "", true},
		{"comment on issue", "issue_comment", `{"issue":{}}`, "", false},
	}
	for _, c := range cases {
		path := filepath.Join(t.TempDir(), "event.json")
		if err := os.WriteFile(path, []byte(c.payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := checkTrust(c.event, path, c.allow); (err != nil) != c.blocked {
			t.Errorf("%s: err = %v, blocked = %v", c.name, err, c.blocked)
		}
	}
}
