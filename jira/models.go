package jira

import "time"

// Issue represents a Jira issue
type Issue struct {
	Key    string      `json:"key"`
	Fields IssueFields `json:"fields"`
}

// IssueFields contains the fields of an issue
type IssueFields struct {
	Summary     string       `json:"summary"`
	Description interface{}  `json:"description"` // Can be string or ADF object
	Status      *Status      `json:"status"`
	Assignee    *User        `json:"assignee"`
	Reporter    *User        `json:"reporter"`
	Priority    *Priority    `json:"priority"`
	IssueType   *IssueType   `json:"issuetype"`
	Created     string       `json:"created"`
	Updated     string       `json:"updated"`
	DueDate     *string      `json:"duedate"`
	IssueLinks  []IssueLink  `json:"issuelinks"`
	Subtasks    []Issue      `json:"subtasks"`
	Parent      *IssueRef    `json:"parent"`
	Attachment  []Attachment `json:"attachment"`
}

// Status represents issue status
type Status struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// User represents a Jira user
type User struct {
	AccountID    string `json:"accountId"`
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
}

// Priority represents issue priority
type Priority struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// IssueType represents the type of issue
type IssueType struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// IssueLink represents a link between issues
type IssueLink struct {
	ID           string    `json:"id"`
	Type         LinkType  `json:"type"`
	OutwardIssue *IssueRef `json:"outwardIssue,omitempty"`
	InwardIssue  *IssueRef `json:"inwardIssue,omitempty"`
}

// LinkType represents the type of link
type LinkType struct {
	Name    string `json:"name"`
	Inward  string `json:"inward"`
	Outward string `json:"outward"`
}

// IssueRef is a reference to an issue
type IssueRef struct {
	Key    string       `json:"key"`
	Fields *IssueFields `json:"fields,omitempty"`
}

// Attachment represents an attached file
type Attachment struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mimeType"`
	Content  string `json:"content"`
	Created  string `json:"created"`
}

// Comment represents an issue comment
type Comment struct {
	ID      string      `json:"id"`
	Author  User        `json:"author"`
	Body    interface{} `json:"body"` // Can be string or ADF object
	Created string      `json:"created"`
	Updated string      `json:"updated"`
}

// CommentsResponse is the response for comments
type CommentsResponse struct {
	Comments   []Comment `json:"comments"`
	StartAt    int       `json:"startAt"`
	MaxResults int       `json:"maxResults"`
	Total      int       `json:"total"`
}

// Transition represents a status transition
type Transition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	To   Status `json:"to"`
}

// TransitionsResponse is the response for transitions
type TransitionsResponse struct {
	Transitions []Transition `json:"transitions"`
}

// ChangelogResponse represents the changelog/history response
type ChangelogResponse struct {
	Values     []ChangelogEntry `json:"values"`
	StartAt    int              `json:"startAt"`
	MaxResults int              `json:"maxResults"`
	Total      int              `json:"total"`
}

// ChangelogEntry represents a single changelog entry
type ChangelogEntry struct {
	ID      string          `json:"id"`
	Author  User            `json:"author"`
	Created string          `json:"created"`
	Items   []ChangelogItem `json:"items"`
}

// ChangelogItem represents a change in the changelog
type ChangelogItem struct {
	Field      string `json:"field"`
	FieldType  string `json:"fieldtype"`
	From       string `json:"from"`
	FromString string `json:"fromString"`
	To         string `json:"to"`
	ToString   string `json:"toString"`
}

// SearchResponse represents the response from a JQL search
type SearchResponse struct {
	Issues     []Issue `json:"issues"`
	StartAt    int     `json:"startAt"`
	MaxResults int     `json:"maxResults"`
	Total      int     `json:"total"`
}

// CachedData represents cached API data
type CachedData struct {
	Data      interface{}
	ExpiresAt time.Time
}

// ExtractTextFromADF extracts plain text from Atlassian Document Format (ADF)
func ExtractTextFromADF(content interface{}) string {
	if content == nil {
		return ""
	}

	// If it's already a string, return it
	if str, ok := content.(string); ok {
		return str
	}

	// If it's an ADF document (map), extract text recursively
	if doc, ok := content.(map[string]interface{}); ok {
		return extractTextFromADFNode(doc)
	}

	return ""
}

// extractTextFromADFNode recursively extracts text from an ADF node
func extractTextFromADFNode(node map[string]interface{}) string {
	var result string

	// Check for text content
	if text, ok := node["text"].(string); ok {
		result += text
	}

	// Process content array recursively
	if content, ok := node["content"].([]interface{}); ok {
		for _, item := range content {
			if childNode, ok := item.(map[string]interface{}); ok {
				childText := extractTextFromADFNode(childNode)
				if childText != "" {
					// Add spacing/newlines based on node type
					nodeType, _ := childNode["type"].(string)
					if nodeType == "paragraph" || nodeType == "heading" {
						if result != "" {
							result += "\n"
						}
						result += childText
						result += "\n"
					} else {
						result += childText
					}
				}
			}
		}
	}

	return result
}
