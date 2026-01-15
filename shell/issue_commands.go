package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// showInfo displays issue information with aligned values
func (s *Shell) showInfo(issueDir string, issueKey string) {
	filePath := filepath.Join(issueDir, issueKey+".info.yaml")
	if _, err := os.Stat(filePath); err != nil {
		if err := s.navigator.MaterializeIfNeeded(filePath); err != nil {
			fmt.Fprintf(os.Stderr, "info: failed to load data: %v\n", err)
			return
		}
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "info: %v\n", err)
		return
	}

	lines := strings.Split(string(content), "\n")
	maxKeyLen := 0
	for _, line := range lines {
		if strings.Contains(line, ": ") {
			parts := strings.SplitN(line, ": ", 2)
			if len(parts[0]) > maxKeyLen {
				maxKeyLen = len(parts[0])
			}
		}
	}

	for _, line := range lines {
		if line == "" {
			continue
		}
		if strings.Contains(line, ": ") {
			parts := strings.SplitN(line, ": ", 2)
			if len(parts) == 2 {
				key := parts[0]
				value := parts[1]

				// Capitalize field name
				if len(key) > 0 {
					key = strings.ToUpper(key[:1]) + key[1:]
				}

				// Format dates as YYYY-MM-DD HH:MM:SS
				if strings.Contains(strings.ToLower(parts[0]), "date") || parts[0] == "created" || parts[0] == "updated" {
					if t, err := time.Parse(time.RFC3339, value); err == nil {
						value = t.Format("2006-01-02 15:04:05")
					}
				}

				dots := strings.Repeat(".", maxKeyLen-len(parts[0])+2)

				// Light blue for field names
				fmt.Printf("\033[94m%s\033[0m%s ", key, dots)

				// Special formatting for specific fields
				if parts[0] == "issuekey" || parts[0] == "key" {
					// Bright yellow for issue key
					fmt.Printf("\033[1;33m%s\033[0m\n", value)
				} else if parts[0] == "summary" {
					// Bold white for summary
					fmt.Printf("\033[1m%s\033[0m\n", value)
				} else if parts[0] == "reporter" && (value == "Former user" || strings.Contains(value, ":")) {
					// Light gray for Former user or account ID
					fmt.Printf("\033[90m%s\033[0m\n", value)
				} else {
					// Regular white for values
					fmt.Printf("%s\n", value)
				}
			}
		}
	}
}

// showDescription displays issue description with markdown formatting
func (s *Shell) showDescription(issueDir string, issueKey string) {
	filePath := filepath.Join(issueDir, issueKey+".description.md")
	if _, err := os.Stat(filePath); err != nil {
		if err := s.navigator.MaterializeIfNeeded(filePath); err != nil {
			fmt.Fprintf(os.Stderr, "description: failed to load data: %v\n", err)
			return
		}
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "description: %v\n", err)
		return
	}

	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			// Main header - cyan bold
			fmt.Printf("\033[1;36m%s\033[0m\n", line)
		} else if strings.HasPrefix(line, "## ") {
			// Subheader - yellow bold
			fmt.Printf("\033[1;33m%s\033[0m\n", line)
		} else if strings.HasPrefix(line, "### ") {
			// Sub-subheader - yellow
			fmt.Printf("\033[33m%s\033[0m\n", line)
		} else if strings.HasPrefix(line, "*") && strings.HasSuffix(line, "*") && !strings.HasPrefix(line, "**") {
			// Italic - gray
			fmt.Printf("\033[90m%s\033[0m\n", line)
		} else if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			// List item - white with colored bullet
			fmt.Printf("\033[36m•\033[0m %s\n", strings.TrimPrefix(strings.TrimPrefix(line, "- "), "* "))
		} else if strings.Contains(line, "http://") || strings.Contains(line, "https://") {
			// Line with links - highlight URLs
			fmt.Println(s.highlightURLs(line))
		} else {
			fmt.Println(line)
		}
	}
}

// highlightURLs highlights URLs in text
func (s *Shell) highlightURLs(text string) string {
	words := strings.Fields(text)
	for i, word := range words {
		if strings.HasPrefix(word, "http://") || strings.HasPrefix(word, "https://") {
			words[i] = fmt.Sprintf("\033[34;4m%s\033[0m", word)
		}
	}
	return strings.Join(words, " ")
}

// showComments displays issue comments
func (s *Shell) showComments(issueDir string, issueKey string) {
	filePath := filepath.Join(issueDir, issueKey+".comments.yaml")
	if _, err := os.Stat(filePath); err != nil {
		if err := s.navigator.MaterializeIfNeeded(filePath); err != nil {
			fmt.Fprintf(os.Stderr, "comments: failed to load data: %v\n", err)
			return
		}
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "comments: %v\n", err)
		return
	}

	lines := strings.Split(string(content), "\n")
	var currentAuthor, currentDate, currentBody string
	inBody := false

	for _, line := range lines {
		if strings.HasPrefix(line, "  - id: ") {
			// New comment starting, print previous if any
			if currentAuthor != "" {
				s.printComment(currentAuthor, currentDate, currentBody)
				currentAuthor, currentDate, currentBody = "", "", ""
			}
			inBody = false
		} else if strings.HasPrefix(line, "    author: ") {
			currentAuthor = strings.TrimPrefix(line, "    author: ")
			inBody = false
		} else if strings.HasPrefix(line, "    created: ") {
			currentDate = strings.TrimPrefix(line, "    created: ")
			inBody = false
		} else if strings.HasPrefix(line, "    body: |") {
			inBody = true
			currentBody = ""
		} else if inBody && strings.HasPrefix(line, "      ") {
			if currentBody != "" {
				currentBody += "\n"
			}
			currentBody += strings.TrimPrefix(line, "      ")
		} else if inBody {
			inBody = false
		}
	}

	// Print last comment
	if currentAuthor != "" {
		s.printComment(currentAuthor, currentDate, currentBody)
	}
}

// printComment prints a single comment
func (s *Shell) printComment(author, date, body string) {
	// Parse date to more readable format
	readableDate := date
	if t, err := time.Parse(time.RFC3339, date); err == nil {
		readableDate = t.Format("2006-01-02 15:04:05")
	}

	fmt.Printf("\033[1;33m%s\033[0m \033[90mon\033[0m \033[36m%s\033[0m:\n", author, readableDate)
	if body != "" {
		for _, line := range strings.Split(body, "\n") {
			fmt.Printf("  %s\n", line)
		}
	}
	fmt.Println()
}

// showTransitions displays status transition history
func (s *Shell) showTransitions(issueDir string, issueKey string) {
	filePath := filepath.Join(issueDir, issueKey+".transitions.yaml")
	if _, err := os.Stat(filePath); err != nil {
		if err := s.navigator.MaterializeIfNeeded(filePath); err != nil {
			fmt.Fprintf(os.Stderr, "transitions: failed to load data: %v\n", err)
			return
		}
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "transitions: %v\n", err)
		return
	}

	type transition struct {
		date        time.Time
		dateStr     string
		from        string
		to          string
		author      string
		authorID    string
		authorEmail string
		elapsedStr  string
	}

	var transitions []transition
	lines := strings.Split(string(content), "\n")
	var currentDate, currentFrom, currentTo, currentAuthor, currentID, currentEmail string

	for _, line := range lines {
		if strings.HasPrefix(line, "  - date: ") {
			if currentDate != "" && currentFrom != "" && currentTo != "" && currentAuthor != "" {
				// Try parsing with the Jira date format (includes +0000 instead of Z)
				t, err := time.Parse("2006-01-02T15:04:05.999-0700", currentDate)
				if err == nil {
					transitions = append(transitions, transition{
						date:        t,
						dateStr:     currentDate,
						from:        currentFrom,
						to:          currentTo,
						author:      currentAuthor,
						authorID:    currentID,
						authorEmail: currentEmail,
					})
				}
			}
			currentDate = strings.TrimPrefix(line, "  - date: ")
			currentFrom, currentTo, currentAuthor, currentID, currentEmail = "", "", "", "", ""
		} else if strings.HasPrefix(line, "    status_from: ") {
			currentFrom = strings.TrimPrefix(line, "    status_from: ")
		} else if strings.HasPrefix(line, "    status_to: ") {
			currentTo = strings.TrimPrefix(line, "    status_to: ")
		} else if strings.HasPrefix(line, "    author_name: ") {
			currentAuthor = strings.TrimPrefix(line, "    author_name: ")
		} else if strings.HasPrefix(line, "    author_id: ") {
			currentID = strings.TrimPrefix(line, "    author_id: ")
		} else if strings.HasPrefix(line, "    author_email: ") {
			currentEmail = strings.TrimPrefix(line, "    author_email: ")
		}
	}

	// Add last transition
	if currentDate != "" && currentFrom != "" && currentTo != "" && currentAuthor != "" {
		t, err := time.Parse("2006-01-02T15:04:05.999-0700", currentDate)
		if err == nil {
			transitions = append(transitions, transition{
				date:        t,
				dateStr:     currentDate,
				from:        currentFrom,
				to:          currentTo,
				author:      currentAuthor,
				authorID:    currentID,
				authorEmail: currentEmail,
			})
		}
	}

	// Calculate time elapsed
	for i := range transitions {
		if i == 0 {
			transitions[i].elapsedStr = "-"
		} else {
			elapsed := transitions[i].date.Sub(transitions[i-1].date)
			days := int(elapsed.Hours() / 24)
			if days == 0 {
				hours := int(elapsed.Hours())
				if hours == 0 {
					transitions[i].elapsedStr = "<1h"
				} else {
					transitions[i].elapsedStr = fmt.Sprintf("%dh", hours)
				}
			} else if days == 1 {
				transitions[i].elapsedStr = "1d"
			} else {
				transitions[i].elapsedStr = fmt.Sprintf("%dd", days)
			}
		}
	}

	if len(transitions) == 0 {
		fmt.Println("No status transitions found")
		return
	}

	// Print header
	fmt.Printf("\033[1m%-20s  %-20s  %-20s  %-8s  %s\033[0m\n",
		"Date", "From", "To", "Elapsed", "Author")
	fmt.Println(strings.Repeat("-", 100))

	// Print transitions
	for _, t := range transitions {
		dateFormatted := t.date.Format("2006-01-02 15:04")

		// Wrap status fields at 20 chars
		statusFrom := t.from
		if len(statusFrom) > 20 {
			statusFrom = statusFrom[:17] + "..."
		}
		statusTo := t.to
		if len(statusTo) > 20 {
			statusTo = statusTo[:17] + "..."
		}

		// Format elapsed - bold cyan if days
		elapsedFormatted := t.elapsedStr
		elapsedPadding := 8 - len(t.elapsedStr)
		if strings.HasSuffix(t.elapsedStr, "d") {
			elapsedFormatted = "\033[1;36m" + t.elapsedStr + "\033[0m" + strings.Repeat(" ", elapsedPadding)
		} else {
			elapsedFormatted = "\033[36m" + t.elapsedStr + "\033[0m" + strings.Repeat(" ", elapsedPadding)
		}

		// Show email or account ID if author is "Former user"
		authorDisplay := t.author
		isFormerUser := false
		if t.author == "Former user" {
			isFormerUser = true
			if t.authorEmail != "" {
				authorDisplay = t.authorEmail
			} else if t.authorID != "" {
				authorDisplay = t.authorID
			}
		}

		// Format author - light gray if showing account ID for Former user
		if isFormerUser && t.authorID != "" && t.authorEmail == "" {
			authorDisplay = "\033[90m" + authorDisplay + "\033[0m"
		}

		fmt.Printf("%-20s  \033[33m%-20s\033[0m  \033[32m%-20s\033[0m  %s  %s\n",
			dateFormatted, statusFrom, statusTo, elapsedFormatted, authorDisplay)
	}
}

// showLinks displays issue links
func (s *Shell) showLinks(issueDir string, issueKey string) {
	linksPath := filepath.Join(issueDir, "links")

	if _, err := os.Stat(linksPath); err != nil {
		fmt.Println("No links found")
		return
	}

	entries, err := os.ReadDir(linksPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "links: %v\n", err)
		return
	}

	if len(entries) == 0 {
		fmt.Println("No links found")
		return
	}

	type linkInfo struct {
		linkType   string
		linkedKey  string
		linkedInfo string
	}

	var links []linkInfo

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		linkType := entry.Name()
		linkPath := filepath.Join(linksPath, linkType)

		linkEntries, err := os.ReadDir(linkPath)
		if err != nil {
			continue
		}

		for _, link := range linkEntries {
			if link.IsDir() {
				linkedKey := link.Name()
				// Try to read the linked issue's info
				linkedInfoPath := filepath.Join(linkPath, linkedKey, linkedKey+".info.yaml")
				summary := ""
				if data, err := os.ReadFile(linkedInfoPath); err == nil {
					for _, line := range strings.Split(string(data), "\n") {
						if strings.HasPrefix(line, "summary: ") {
							summary = strings.TrimPrefix(line, "summary: ")
							break
						}
					}
				}
				links = append(links, linkInfo{
					linkType:   linkType,
					linkedKey:  linkedKey,
					linkedInfo: summary,
				})
			}
		}
	}

	if len(links) == 0 {
		fmt.Println("No links found")
		return
	}

	// Print header
	fmt.Printf("\033[1m%-12s  %-20s  %-12s  %s\033[0m\n", "Key", "Link Type", "Linked Key", "Linked Summary")
	fmt.Println(strings.Repeat("-", 100))

	// Print links
	for _, link := range links {
		fmt.Printf("\033[36m%-12s\033[0m  \033[33m%-20s\033[0m  \033[36m%-12s\033[0m  %s\n",
			issueKey, link.linkType, link.linkedKey, link.linkedInfo)
	}
}

// showAttachments displays issue attachments
func (s *Shell) showAttachments(issueDir string, issueKey string) {
	// Need to fetch fresh issue data to get attachments
	issue, err := s.navigator.GetIssue(issueKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "attachments: %v\n", err)
		return
	}

	if len(issue.Fields.Attachment) == 0 {
		fmt.Println("No attachments found")
		return
	}

	for _, att := range issue.Fields.Attachment {
		fmt.Printf("\033[33m%s\033[0m: \033[34;4m%s\033[0m\n", att.Filename, att.Content)
	}
}

// executeIssuesCommand lists all issues in the current folder
func (s *Shell) executeIssuesCommand(args []string) {
	realPath := s.navigator.GetRealPath()

	// Get all entries in current directory
	entries, err := s.navigator.ListDir(".")
	if err != nil {
		fmt.Fprintf(os.Stderr, "issues: %v\n", err)
		return
	}

	type issueInfo struct {
		key       string
		issueType string
		priority  string
		summary   string
		status    string
		assignee  string
	}

	var issues []issueInfo

	for _, entry := range entries {
		if !entry.IsDir || !strings.Contains(entry.Name, "-") || strings.HasPrefix(entry.Name, ".") {
			continue
		}

		// Skip links and parent directories
		if entry.Name == "links" || entry.Name == "parent" {
			continue
		}

		issueKey := entry.Name
		infoPath := filepath.Join(realPath, issueKey, issueKey+".info.yaml")

		// Check if this is an imported issue folder
		importedMarker := filepath.Join(realPath, issueKey, ".imported")
		if _, err := os.Stat(importedMarker); err != nil {
			// Not an imported folder, skip
			continue
		}

		if data, err := os.ReadFile(infoPath); err == nil {
			var info issueInfo
			info.key = issueKey

			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "type: ") {
					info.issueType = strings.TrimPrefix(line, "type: ")
				} else if strings.HasPrefix(line, "priority: ") {
					info.priority = strings.TrimPrefix(line, "priority: ")
				} else if strings.HasPrefix(line, "summary: ") {
					info.summary = strings.TrimPrefix(line, "summary: ")
				} else if strings.HasPrefix(line, "status: ") {
					info.status = strings.TrimPrefix(line, "status: ")
				} else if strings.HasPrefix(line, "assignee: ") {
					info.assignee = strings.TrimPrefix(line, "assignee: ")
				}
			}

			issues = append(issues, info)
		}
	}

	if len(issues) == 0 {
		fmt.Println("No issues found in current directory")
		return
	}

	// Print header
	fmt.Printf("\033[1m%-12s  %-10s  %-10s  %-42s  %-15s  %-27s\033[0m\n",
		"Key", "Type", "Priority", "Summary", "Status", "Assignee")
	fmt.Println(strings.Repeat("-", 125))

	// Print issues
	for _, issue := range issues {
		// Wrap summary to 40 chars
		summary := issue.summary
		if len(summary) > 40 {
			summary = summary[:37] + "..."
		}

		// Wrap assignee to 25 chars
		assignee := issue.assignee
		if len(assignee) > 25 {
			assignee = assignee[:22] + "..."
		}

		fmt.Printf("\033[36m%-12s\033[0m  %-10s  %-10s  %-42s  \033[33m%-15s\033[0m  %-27s\n",
			issue.key, issue.issueType, issue.priority, summary, issue.status, assignee)
	}
}
