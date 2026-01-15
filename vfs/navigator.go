package vfs

import (
	"fmt"
	"jirafs/jira"
	"os"
	"path/filepath"
	"strings"
)

// Navigator handles virtual filesystem navigation
type Navigator struct {
	client      *jira.Client
	workDir     string
	currentPath string // Virtual path relative to workDir
}

// NewNavigator creates a new navigator
func NewNavigator(client *jira.Client, workDir string) *Navigator {
	return &Navigator{
		client:      client,
		workDir:     workDir,
		currentPath: "",
	}
}

// CurrentPath returns the current virtual path
func (n *Navigator) CurrentPath() string {
	if n.currentPath == "" {
		return "/"
	}
	return n.currentPath
}

// GetRealPath returns the real filesystem path
func (n *Navigator) GetRealPath() string {
	return filepath.Join(n.workDir, n.currentPath)
}

// ChangeDir changes the current directory
func (n *Navigator) ChangeDir(path string) error {
	// Resolve target path
	targetPath := n.resolvePath(path)

	// Check if it exists
	realPath := filepath.Join(n.workDir, targetPath)
	info, err := os.Stat(realPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no such directory: %s", path)
		}
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", path)
	}

	n.currentPath = targetPath
	return nil
}

// MakeDir creates a new directory
func (n *Navigator) MakeDir(path string) error {
	targetPath := n.resolvePath(path)
	realPath := filepath.Join(n.workDir, targetPath)
	return os.MkdirAll(realPath, 0755)
}

// ResolvePath resolves a path relative to current directory
func (n *Navigator) ResolvePath(path string) (string, error) {
	resolved := n.resolvePath(path)
	realPath := filepath.Join(n.workDir, resolved)

	// Check if it exists or needs materialization
	if _, err := os.Stat(realPath); err != nil {
		if os.IsNotExist(err) {
			// Check if it's a potential issue file
			if n.isIssueFile(resolved) {
				return realPath, nil // Will be materialized
			}
			return "", fmt.Errorf("no such file or directory: %s", path)
		}
		return "", err
	}

	return realPath, nil
}

// resolvePath resolves a path (handles . .. / and relative paths)
func (n *Navigator) resolvePath(path string) string {
	if path == "" {
		return n.currentPath
	}

	// Absolute path from root
	if strings.HasPrefix(path, "/") {
		return filepath.Clean(path[1:])
	}

	// Relative to current
	combined := filepath.Join(n.currentPath, path)
	return filepath.Clean(combined)
}

// isIssueFile checks if a path looks like an issue file
func (n *Navigator) isIssueFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, ".info") ||
		strings.HasSuffix(base, ".comments") ||
		strings.HasSuffix(base, ".transitions")
}

// DirEntry represents a directory entry
type DirEntry struct {
	Name   string
	IsDir  bool
	IsExec bool
	Exists bool // false if not materialized yet
}

// ListDir lists directory contents
func (n *Navigator) ListDir(path string) ([]DirEntry, error) {
	targetPath := n.resolvePath(path)
	realPath := filepath.Join(n.workDir, targetPath)
	entries, err := os.ReadDir(realPath)
	if err != nil {
		return nil, err
	}

	// Check if this is an issue directory (contains a dash in name)
	dirName := filepath.Base(realPath)
	isIssueDir := strings.Contains(dirName, "-") && !strings.HasPrefix(dirName, ".")

	// Check for .jql file to populate issues
	var issues []jira.Issue
	jqlPath := filepath.Join(realPath, ".jql")
	if _, err := os.Stat(jqlPath); err == nil {
		issues, err = n.getIssuesFromJQL(realPath)
		if err != nil {
			// Don't fail, just log
			fmt.Fprintf(os.Stderr, "Warning: failed to fetch issues from JQL: %v\n", err)
		}
	}

	// Sync folder structure - remove imported folders for issues no longer in results
	// If no .jql file, this will remove all imported folders
	if err := n.syncIssueFolders(realPath, issues); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to sync issue folders: %v\n", err)
	}

	// Build result
	var result []DirEntry

	// Add real entries
	for _, entry := range entries {
		de := DirEntry{
			Name:   entry.Name(),
			IsDir:  entry.IsDir(),
			Exists: true,
		}

		// Check if executable
		if !entry.IsDir() {
			if info, err := entry.Info(); err == nil {
				de.IsExec = info.Mode()&0111 != 0
			}
		}

		result = append(result, de)
	}

	// If this is an issue directory, add virtual issue files
	if isIssueDir {
		issueKey := dirName
		fileMap := make(map[string]bool)
		for _, entry := range result {
			fileMap[entry.Name] = true
		}

		// Add .info.yaml file (should be materialized already)
		for _, suffix := range []string{".info.yaml"} {
			filename := issueKey + suffix
			if !fileMap[filename] {
				filePath := filepath.Join(realPath, filename)
				_, err := os.Stat(filePath)

				result = append(result, DirEntry{
					Name:   filename,
					IsDir:  false,
					Exists: err == nil,
				})
			}
		}

		// Add description.md file (should be materialized already)
		for _, suffix := range []string{".description.md"} {
			filename := issueKey + suffix
			if !fileMap[filename] {
				filePath := filepath.Join(realPath, filename)
				_, err := os.Stat(filePath)

				result = append(result, DirEntry{
					Name:   filename,
					IsDir:  false,
					Exists: err == nil,
				})
			}
		}

		// Add lazy-loaded files (.comments.yaml, .transitions.yaml)
		for _, suffix := range []string{".comments.yaml", ".transitions.yaml"} {
			filename := issueKey + suffix
			if !fileMap[filename] {
				filePath := filepath.Join(realPath, filename)
				_, err := os.Stat(filePath)

				result = append(result, DirEntry{
					Name:   filename,
					IsDir:  false,
					Exists: err == nil,
				})
			}
		}

		// Add links and parent directories if they exist
		for _, dirName := range []string{"links", "parent"} {
			if !fileMap[dirName] {
				dirPath := filepath.Join(realPath, dirName)
				if info, err := os.Stat(dirPath); err == nil && info.IsDir() {
					result = append(result, DirEntry{
						Name:   dirName,
						IsDir:  true,
						Exists: true,
					})
				}
			}
		}

		return result, nil
	}

	// Add issue directories from JQL
	issueMap := make(map[string]bool)
	for _, entry := range result {
		issueMap[entry.Name] = true
	}

	for _, issue := range issues {
		if !issueMap[issue.Key] {
			// Create issue directory if it doesn't exist
			issueDir := filepath.Join(realPath, issue.Key)
			os.MkdirAll(issueDir, 0755)

			result = append(result, DirEntry{
				Name:   issue.Key,
				IsDir:  true,
				Exists: true,
			})
			issueMap[issue.Key] = true
		}
	}

	return result, nil
}

// ExecuteJQL executes a JQL query and returns JSON
func (n *Navigator) ExecuteJQL(jql string) (string, error) {
	result, err := n.client.SearchJSON(strings.TrimSpace(jql))
	if err != nil {
		return "", fmt.Errorf("JQL query failed: %w", err)
	}
	return result, nil
}

// MaterializeIfNeeded materializes an issue file if needed
func (n *Navigator) MaterializeIfNeeded(path string) error {
	// Check if file exists and is recent
	info, err := os.Stat(path)
	if err == nil {
		// File exists, check TTL
		materializer := NewMaterializer(n.client, n.workDir)
		if !materializer.IsExpired(path, info) {
			return nil // Still valid
		}
	}

	// Need to materialize
	materializer := NewMaterializer(n.client, n.workDir)
	return materializer.Materialize(path)
}

// GetIssue fetches an issue from Jira
func (n *Navigator) GetIssue(issueKey string) (*jira.Issue, error) {
	return n.client.GetIssue(issueKey)
}

// getIssuesFromJQL fetches issues from a JQL file with minimal fields
func (n *Navigator) getIssuesFromJQL(dirPath string) ([]jira.Issue, error) {
	jqlPath := filepath.Join(dirPath, ".jql")
	jqlBytes, err := os.ReadFile(jqlPath)
	if err != nil {
		return nil, err
	}

	jql := strings.TrimSpace(string(jqlBytes))
	if jql == "" {
		return nil, nil
	}

	// Fetch all issues with fields needed for .info (no expansions)
	issues, err := n.client.SearchAllLight(jql)
	if err != nil {
		return nil, err
	}

	// Immediately materialize .info files for all issues
	materializer := NewMaterializer(n.client, n.workDir)
	for _, issue := range issues {
		issueDir := filepath.Join(dirPath, issue.Key)
		os.MkdirAll(issueDir, 0755)

		// Mark this as an imported folder from Jira
		importedMarker := filepath.Join(issueDir, ".imported")
		if _, err := os.Stat(importedMarker); err != nil {
			// Create marker file
			os.WriteFile(importedMarker, []byte{}, 0644)
		}

		infoPath := filepath.Join(issueDir, issue.Key+".info.yaml")
		// Only create if doesn't exist or is expired
		if info, err := os.Stat(infoPath); err != nil || materializer.IsExpired(infoPath, info) {
			if err := materializer.MaterializeInfoFromIssue(&issue, infoPath); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to materialize info for %s: %v\n", issue.Key, err)
			}
		}

		// Also create description.md file
		descPath := filepath.Join(issueDir, issue.Key+".description.md")
		if info, err := os.Stat(descPath); err != nil || materializer.IsExpired(descPath, info) {
			if err := materializer.MaterializeDescriptionFromIssue(&issue, descPath); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to materialize description for %s: %v\n", issue.Key, err)
			}
		}

		// Create links structure if issue has links
		if len(issue.Fields.IssueLinks) > 0 {
			if err := n.createLinkStructure(issueDir, issue.Fields.IssueLinks); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to create link structure for %s: %v\n", issue.Key, err)
			}
		}

		// Create parent structure if issue has parent
		if issue.Fields.Parent != nil {
			if err := n.createParentStructure(issueDir, issue.Fields.Parent.Key); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to create parent structure for %s: %v\n", issue.Key, err)
			}
		}
	}

	return issues, nil
}

// createLinkStructure creates the links folder structure
func (n *Navigator) createLinkStructure(issueDir string, links []jira.IssueLink) error {
	linksDir := filepath.Join(issueDir, "links")

	// Clear existing links structure
	os.RemoveAll(linksDir)

	if err := os.MkdirAll(linksDir, 0755); err != nil {
		return err
	}

	// Group links by type
	linksByType := make(map[string][]string)
	for _, link := range links {
		var linkType string
		var targetKey string

		if link.OutwardIssue != nil {
			// This issue links to another (outward)
			linkType = strings.ToLower(strings.ReplaceAll(link.Type.Outward, " ", ""))
			targetKey = link.OutwardIssue.Key
		} else if link.InwardIssue != nil {
			// Another issue links to this one (inward)
			linkType = strings.ToLower(strings.ReplaceAll(link.Type.Inward, " ", ""))
			targetKey = link.InwardIssue.Key
		}

		if linkType != "" && targetKey != "" {
			linksByType[linkType] = append(linksByType[linkType], targetKey)
		}
	}

	// Create subdirectories for each link type
	for linkType, targets := range linksByType {
		typeDir := filepath.Join(linksDir, linkType)
		if err := os.MkdirAll(typeDir, 0755); err != nil {
			return err
		}

		// Create symlinks or directories for each target
		for _, target := range targets {
			targetPath := filepath.Join(typeDir, target)
			if err := os.MkdirAll(targetPath, 0755); err != nil {
				return err
			}
		}
	}

	return nil
}

// createParentStructure creates the parent folder with a link to the parent issue
func (n *Navigator) createParentStructure(issueDir string, parentKey string) error {
	parentDir := filepath.Join(issueDir, "parent")

	// Clear existing parent structure
	os.RemoveAll(parentDir)

	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return err
	}

	// Create parent issue directory
	parentIssuePath := filepath.Join(parentDir, parentKey)
	return os.MkdirAll(parentIssuePath, 0755)
}

// syncIssueFolders removes imported folders for issues not in the current JQL results
// If currentIssues is empty (no .jql file), removes all imported folders
func (n *Navigator) syncIssueFolders(dirPath string, currentIssues []jira.Issue) error {
	// Build set of current issue keys
	currentKeys := make(map[string]bool)
	for _, issue := range currentIssues {
		currentKeys[issue.Key] = true
	}

	// Read directory entries
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return err
	}

	// Remove imported directories that are not in current issues
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		// Skip special directories
		if entry.Name() == "." || entry.Name() == ".." || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		// Check if this is an imported folder by looking for .imported marker
		issueDirPath := filepath.Join(dirPath, entry.Name())
		importedMarker := filepath.Join(issueDirPath, ".imported")
		if _, err := os.Stat(importedMarker); err != nil {
			// No .imported marker, this is a user-created folder, keep it
			continue
		}

		// This is an imported folder - remove if not in current results
		if !currentKeys[entry.Name()] {
			if err := os.RemoveAll(issueDirPath); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to remove old issue directory %s: %v\n", entry.Name(), err)
			}
		}
	}

	return nil
}

// GetJiraURL returns the Jira URL from the client config
func (n *Navigator) GetJiraURL() string {
	if n.client == nil {
		return ""
	}
	return n.client.GetURL()
}
