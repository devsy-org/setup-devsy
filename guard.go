package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type repositoryRef struct {
	FullName string `json:"full_name"`
}

type event struct {
	Repository  repositoryRef `json:"repository"`
	PullRequest *struct {
		Head struct {
			Repo *repositoryRef `json:"repo"`
		} `json:"head"`
	} `json:"pull_request"`
	WorkflowRun *struct {
		HeadRepository *repositoryRef `json:"head_repository"`
	} `json:"workflow_run"`
	Issue *struct {
		PullRequest *struct{} `json:"pull_request"`
	} `json:"issue"`
}

func sameRepository(head *repositoryRef, base repositoryRef) bool {
	return head != nil && base.FullName != "" && strings.EqualFold(head.FullName, base.FullName)
}

func strangersCode(name string, e event) bool {
	switch name {
	case "pull_request_target":
		return e.PullRequest == nil || !sameRepository(e.PullRequest.Head.Repo, e.Repository)
	case "workflow_run":
		return e.WorkflowRun == nil || !sameRepository(e.WorkflowRun.HeadRepository, e.Repository)
	case "issue_comment":
		return e.Issue == nil || e.Issue.PullRequest != nil
	}
	return false
}

func checkTrust(name, path, allow string) error {
	switch name {
	case "pull_request_target", "workflow_run", "issue_comment":
	default:
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(allow), "true") {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read the event that started this workflow: %w", err)
	}
	var e event
	if err := json.Unmarshal(data, &e); err != nil {
		return fmt.Errorf("parse the event that started this workflow: %w", err)
	}
	if !strangersCode(name, e) {
		return nil
	}
	return fmt.Errorf("not running the dev container: a %s job can hold secrets and this one may have checked out "+
		"code from someone else's repository. Use the pull_request event instead, or set trust-untrusted-code: true "+
		"after reviewing the code", name)
}
