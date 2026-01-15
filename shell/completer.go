package shell

import (
	"jirafs/vfs"
	"strings"
)

// completer implements readline.AutoCompleter
type completer struct {
	navigator *vfs.Navigator
}

// newCompleter creates a new autocompleter
func newCompleter(navigator *vfs.Navigator) *completer {
	return &completer{
		navigator: navigator,
	}
}

// Do implements the AutoCompleter interface
func (c *completer) Do(line []rune, pos int) (newLine [][]rune, length int) {
	lineStr := string(line[:pos])
	fields := strings.Fields(lineStr)

	// If empty or only whitespace, show built-in commands
	if len(fields) == 0 {
		return c.completeCommand("")
	}

	// Get the command
	cmd := fields[0]

	// If we're still typing the command (no space after it)
	if !strings.HasSuffix(lineStr, " ") && len(fields) == 1 {
		return c.completeCommand(cmd)
	}

	// Get the partial path argument
	partial := ""
	if len(fields) > 1 {
		partial = fields[len(fields)-1]
	}

	// Commands that take paths as arguments
	switch cmd {
	case "cd", "ls", "mkdir":
		return c.completePath(partial)
	case "cat", "less", "more", "head", "tail", "grep", "vim", "nano", "rm", "cp", "mv", "chmod", "chown":
		// These bash commands also take file paths
		return c.completePath(partial)
	default:
		return nil, 0
	}
}

// completeCommand completes built-in command names
func (c *completer) completeCommand(partial string) ([][]rune, int) {
	// Built-in commands
	builtins := []string{"cd", "ls", "pwd", "mkdir", "help", "exit", "quit", "open"}

	// Custom commands
	customCommands := []string{"info", "comments", "transitions", "description", "links", "attachments", "issues"}

	// Common bash commands
	bashCommands := []string{
		"cat", "less", "more", "head", "tail", "grep", "awk", "sed",
		"find", "sort", "uniq", "wc", "cut", "tr", "jq", "vim", "nano",
		"echo", "touch", "rm", "cp", "mv", "chmod", "chown",
	}

	commands := append(append(builtins, customCommands...), bashCommands...)
	var matches []string

	// Check commands
	partialLower := strings.ToLower(partial)
	for _, cmd := range commands {
		if strings.HasPrefix(strings.ToLower(cmd), partialLower) {
			matches = append(matches, cmd)
		}
	}

	return c.makeCompletions(matches, partial)
}

// completePath completes file and directory paths
func (c *completer) completePath(partial string) ([][]rune, int) {
	// Determine the directory to list and the prefix to match
	dir := "."
	prefix := partial

	if idx := strings.LastIndex(partial, "/"); idx >= 0 {
		dir = partial[:idx+1]
		if dir == "" {
			dir = "/"
		}
		prefix = partial[idx+1:]
	}

	// List directory
	entries, err := c.navigator.ListDir(dir)
	if err != nil {
		return nil, 0
	}

	// Find matches
	var matches []string
	prefixLower := strings.ToLower(prefix)
	for _, entry := range entries {
		// Skip hidden files unless user is explicitly typing them
		if strings.HasPrefix(entry.Name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}

		if strings.HasPrefix(strings.ToLower(entry.Name), prefixLower) {
			name := entry.Name
			if entry.IsDir {
				name += "/"
			}
			if dir != "." && dir != "" {
				matches = append(matches, dir+name)
			} else {
				matches = append(matches, name)
			}
		}
	}

	return c.makeCompletions(matches, partial)
}

// makeCompletions converts string matches to readline format
func (c *completer) makeCompletions(matches []string, partial string) ([][]rune, int) {
	if len(matches) == 0 {
		return nil, 0
	}

	var result [][]rune
	for _, match := range matches {
		// Only return the part that needs to be added
		suffix := match[len(partial):]
		result = append(result, []rune(suffix))
	}

	return result, len(partial)
}
