package vfs

import (
	"fmt"
	"jirafs/jira"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Materializer handles file materialization from Jira
type Materializer struct {
	client  *jira.Client
	workDir string
}

// NewMaterializer creates a new materializer
func NewMaterializer(client *jira.Client, workDir string) *Materializer {
	return &Materializer{
		client:  client,
		workDir: workDir,
	}
}

// IsExpired checks if a file has expired based on TTL
func (m *Materializer) IsExpired(path string, info os.FileInfo) bool {
	ttl := m.getTTL(filepath.Dir(path))
	if ttl == 0 {
		return false // No expiration
	}

	age := time.Since(info.ModTime())
	return age > ttl
}

// getTTL gets the TTL for a directory
func (m *Materializer) getTTL(dir string) time.Duration {
	// Look for .cache file in directory
	cachePath := filepath.Join(dir, ".cache")
	if data, err := os.ReadFile(cachePath); err == nil {
		if ttl, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			return time.Duration(ttl) * time.Second
		}
	}

	// Look in parent directory
	parent := filepath.Dir(dir)
	if parent != dir && parent != m.workDir {
		return m.getTTL(parent)
	}

	// Use DEFAULT_CACHE_TTL from environment
	if ttlStr := os.Getenv("DEFAULT_CACHE_TTL"); ttlStr != "" {
		if ttl, err := strconv.Atoi(ttlStr); err == nil {
			return time.Duration(ttl) * time.Second
		}
	}

	// Default to 5 minutes
	return 300 * time.Second
}

// Materialize creates/updates a file from Jira
func (m *Materializer) Materialize(path string) error {
	// Determine issue key and file type from path
	base := filepath.Base(path)
	dir := filepath.Dir(path)
	issueKey := filepath.Base(dir)

	var content string
	var err error

	if strings.HasSuffix(base, ".info.yaml") {
		content, err = m.materializeInfo(issueKey)
	} else if strings.HasSuffix(base, ".comments.yaml") {
		content, err = m.materializeComments(issueKey)
	} else if strings.HasSuffix(base, ".transitions.yaml") {
		content, err = m.materializeTransitions(issueKey)
	} else if strings.HasSuffix(base, ".description.md") {
		content, err = m.materializeDescription(issueKey)
	} else {
		return fmt.Errorf("unknown file type: %s", base)
	}

	if err != nil {
		return err
	}

	// Ensure directory exists
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Write file
	return os.WriteFile(path, []byte(content), 0644)
}

// materializeInfo fetches issue info
func (m *Materializer) materializeInfo(issueKey string) (string, error) {
	issue, err := m.client.GetIssue(issueKey)
	if err != nil {
		return "", err
	}

	return m.formatIssueInfo(issue), nil
}

// MaterializeInfoFromIssue creates an info file from an already-fetched issue
func (m *Materializer) MaterializeInfoFromIssue(issue *jira.Issue, path string) error {
	content := m.formatIssueInfo(issue)

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Write file
	return os.WriteFile(path, []byte(content), 0644)
}

// MaterializeDescriptionFromIssue creates a description file from an already-fetched issue
func (m *Materializer) MaterializeDescriptionFromIssue(issue *jira.Issue, path string) error {
	var sb strings.Builder
	sb.WriteString("# Description\n\n")

	if issue.Fields.Description != nil {
		descText := jira.ExtractTextFromADF(issue.Fields.Description)
		if descText != "" {
			sb.WriteString(descText)
			sb.WriteString("\n")
		} else {
			sb.WriteString("*No description provided*\n")
		}
	} else {
		sb.WriteString("*No description provided*\n")
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Write file
	return os.WriteFile(path, []byte(sb.String()), 0644)
}

// materializeDescription fetches issue description as markdown
func (m *Materializer) materializeDescription(issueKey string) (string, error) {
	issue, err := m.client.GetIssue(issueKey)
	if err != nil {
		return "", err
	}

	if issue.Fields.Description == nil {
		return "# Description\n\n*No description provided*\n", nil
	}

	descText := jira.ExtractTextFromADF(issue.Fields.Description)
	if descText == "" {
		return "# Description\n\n*No description provided*\n", nil
	}

	var sb strings.Builder
	sb.WriteString("# Description\n\n")
	sb.WriteString(descText)
	sb.WriteString("\n")

	return sb.String(), nil
}

// materializeComments fetches issue comments
func (m *Materializer) materializeComments(issueKey string) (string, error) {
	commentsResp, err := m.client.GetComments(issueKey, 0, 100)
	if err != nil {
		return "", err
	}

	return m.formatComments(commentsResp.Comments), nil
}

// materializeTransitions fetches issue changelog history (status changes)
func (m *Materializer) materializeTransitions(issueKey string) (string, error) {
	// Fetch all changelog entries
	var allEntries []jira.ChangelogEntry
	startAt := 0
	maxResults := 100

	for {
		changelog, err := m.client.GetChangelog(issueKey, startAt, maxResults)
		if err != nil {
			return "", err
		}

		allEntries = append(allEntries, changelog.Values...)

		if startAt+len(changelog.Values) >= changelog.Total {
			break
		}

		startAt += len(changelog.Values)
	}

	return m.formatTransitions(allEntries), nil
}

// formatIssueInfo formats issue info as YAML
func (m *Materializer) formatIssueInfo(issue *jira.Issue) string {
	var sb strings.Builder

	sb.WriteString("key: " + issue.Key + "\n")
	sb.WriteString("summary: " + yamlString(issue.Fields.Summary) + "\n")
	sb.WriteString("status: " + issue.Fields.Status.Name + "\n")
	sb.WriteString("type: " + issue.Fields.IssueType.Name + "\n")
	sb.WriteString("priority: " + issue.Fields.Priority.Name + "\n")

	if issue.Fields.Assignee != nil {
		sb.WriteString("assignee: " + issue.Fields.Assignee.DisplayName + "\n")
	} else {
		sb.WriteString("assignee: Unassigned\n")
	}

	if issue.Fields.Reporter != nil {
		reporter := issue.Fields.Reporter.DisplayName
		if reporter == "Former user" && issue.Fields.Reporter.AccountID != "" {
			reporter = issue.Fields.Reporter.AccountID
		}
		sb.WriteString("reporter: " + reporter + "\n")
	}

	sb.WriteString("created: " + issue.Fields.Created + "\n")
	sb.WriteString("updated: " + issue.Fields.Updated + "\n")

	return sb.String()
}

// formatComments formats comments as YAML
func (m *Materializer) formatComments(comments []jira.Comment) string {
	if len(comments) == 0 {
		return "comments: []\n"
	}

	var sb strings.Builder
	sb.WriteString("comments:\n")

	for _, comment := range comments {
		sb.WriteString("  - id: " + comment.ID + "\n")
		sb.WriteString("    author: " + comment.Author.DisplayName + "\n")
		if comment.Author.EmailAddress != "" {
			sb.WriteString("    email: " + comment.Author.EmailAddress + "\n")
		}
		sb.WriteString("    created: " + comment.Created + "\n")
		if comment.Updated != comment.Created {
			sb.WriteString("    updated: " + comment.Updated + "\n")
		}

		body := jira.ExtractTextFromADF(comment.Body)
		if body != "" {
			sb.WriteString("    body: |\n")
			for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
				sb.WriteString("      " + line + "\n")
			}
		}
	}

	return sb.String()
}

// formatTransitions formats changelog history as YAML
func (m *Materializer) formatTransitions(entries []jira.ChangelogEntry) string {
	if len(entries) == 0 {
		return "transitions: []\n"
	}

	var sb strings.Builder
	sb.WriteString("transitions:\n")

	for _, entry := range entries {
		for _, item := range entry.Items {
			if item.Field == "status" {
				sb.WriteString("  - date: " + entry.Created + "\n")
				sb.WriteString("    author_name: " + entry.Author.DisplayName + "\n")
				if entry.Author.AccountID != "" {
					sb.WriteString("    author_id: " + entry.Author.AccountID + "\n")
				}
				if entry.Author.EmailAddress != "" {
					sb.WriteString("    author_email: " + entry.Author.EmailAddress + "\n")
				}
				sb.WriteString("    status_from: " + item.FromString + "\n")
				sb.WriteString("    status_to: " + item.ToString + "\n")
			}
		}
	}

	return sb.String()
}

// yamlString escapes strings for YAML if needed
func yamlString(s string) string {
	if strings.ContainsAny(s, ":\n\r\"") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return "\"" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "\"", "\\\"") + "\""
	}
	return s
}
