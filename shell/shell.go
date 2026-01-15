package shell

import (
	"bytes"
	"fmt"
	"io"
	"jirafs/vfs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/chzyer/readline"
)

// Shell represents the interactive shell
type Shell struct {
	navigator *vfs.Navigator
	executor  *Executor
	rl        *readline.Instance
}

// NewShell creates a new shell
func NewShell(navigator *vfs.Navigator) (*Shell, error) {
	executor := NewExecutor(navigator)

	rl, err := readline.NewEx(&readline.Config{
		Prompt:            "> ",
		HistoryFile:       filepath.Join(os.Getenv("HOME"), ".jirafs_history"),
		InterruptPrompt:   "^C",
		EOFPrompt:         "exit",
		HistorySearchFold: true,
		AutoComplete:      newCompleter(navigator),
	})
	if err != nil {
		return nil, err
	}

	return &Shell{
		navigator: navigator,
		executor:  executor,
		rl:        rl,
	}, nil
}

// Run starts the shell loop
func (s *Shell) Run() error {
	defer s.rl.Close()

	for {
		// Update prompt
		s.rl.SetPrompt(s.getPrompt())

		// Read line
		line, err := s.rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				continue
			} else if err == io.EOF {
				return nil
			}
			return err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		s.executeString(line)
	}
}

// ExecuteString executes a command string (supports && and pipes)
func (s *Shell) ExecuteString(line string) error {
	s.executeString(line)
	return nil
}

func (s *Shell) executeString(line string) {
	// Split by && for chaining commands
	commands := strings.Split(line, "&&")
	for _, cmd := range commands {
		cmd = strings.TrimSpace(cmd)
		if cmd == "" {
			continue
		}

		// Try built-in commands first
		if s.executeBuiltin(cmd) {
			continue
		}

		// Parse and execute command
		parsedCmd, err := ParseCommand(cmd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing command: %v\n", err)
			continue
		}

		if parsedCmd == nil {
			continue
		}

		if err := s.executor.Execute(parsedCmd); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
	}
}

// executeBuiltin executes built-in commands
func (s *Shell) executeBuiltin(line string) bool {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return true
	}

	cmd := parts[0]
	args := parts[1:]

	switch cmd {
	case "exit", "quit":
		os.Exit(0)
		return true

	case "cd":
		path := "/"
		if len(args) > 0 {
			path = args[0]
		}
		if err := s.navigator.ChangeDir(path); err != nil {
			fmt.Fprintf(os.Stderr, "cd: %v\n", err)
		}
		return true

	case "pwd":
		fmt.Println(s.navigator.CurrentPath())
		return true

	case "ls":
		// Parse ls flags
		showAll := false
		longFormat := false
		var targetPath string

		for _, arg := range args {
			if arg == "--help" {
				fmt.Println("Usage: ls [OPTIONS] [PATH]")
				fmt.Println("\nOptions:")
				fmt.Println("  -a           Show hidden files (starting with .)")
				fmt.Println("  -l           Long format (detailed view)")
				fmt.Println("  --help       Show this help message")
				return true
			} else if arg == "-a" {
				showAll = true
			} else if arg == "-l" {
				longFormat = true
			} else if arg == "-la" || arg == "-al" {
				showAll = true
				longFormat = true
			} else if !strings.HasPrefix(arg, "-") {
				targetPath = arg
			}
		}

		if targetPath == "" {
			targetPath = "."
		}

		s.executeLS(targetPath, showAll, longFormat)
		return true

	case "mkdir":
		if len(args) == 0 {
			fmt.Fprintf(os.Stderr, "mkdir: missing operand\n")
			return true
		}
		for _, path := range args {
			if err := s.navigator.MakeDir(path); err != nil {
				fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
			}
		}
		return true

	case "help", "?":
		s.showHelp()
		return true

	case "info", "comments", "transitions", "description", "links", "attachments":
		// Check if there's a pipe
		if strings.Contains(line, "|") {
			// Handle piping
			s.executeIssueCommandWithPipe(line)
		} else {
			s.executeIssueCommand(cmd, args)
		}
		return true

	case "issues":
		s.executeIssuesCommand(args)
		return true

	case "open":
		s.executeOpen(args)
		return true

	default:
		return false
	}
}

// executeLS executes ls command with colors and flags
func (s *Shell) executeLS(path string, showAll bool, longFormat bool) {
	entries, err := s.navigator.ListDir(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ls: %v\n", err)
		return
	}

	// Filter hidden files if -a not specified
	var filtered []vfs.DirEntry
	for _, entry := range entries {
		if !showAll && strings.HasPrefix(entry.Name, ".") {
			continue
		}
		filtered = append(filtered, entry)
	}

	// Sort entries: by type first (dir, file, exec, unmaterialized), then by name
	sort.Slice(filtered, func(i, j int) bool {
		// Define type priority
		typeI := 0
		if filtered[i].IsDir {
			typeI = 0
		} else if filtered[i].Exists && filtered[i].IsExec {
			typeI = 1
		} else if filtered[i].Exists {
			typeI = 2
		} else {
			typeI = 3 // unmaterialized
		}

		typeJ := 0
		if filtered[j].IsDir {
			typeJ = 0
		} else if filtered[j].Exists && filtered[j].IsExec {
			typeJ = 1
		} else if filtered[j].Exists {
			typeJ = 2
		} else {
			typeJ = 3 // unmaterialized
		}

		if typeI != typeJ {
			return typeI < typeJ
		}
		return filtered[i].Name < filtered[j].Name
	})

	if longFormat {
		// Long format: permissions, date, type, name
		for _, entry := range filtered {
			perms := "-rw-r--r--"
			typeStr := "file "
			if entry.IsDir {
				perms = "drwxr-xr-x"
				typeStr = "dir  "
			} else if entry.IsExec {
				perms = "-rwxr-xr-x"
				typeStr = "exec "
			}
			if !entry.Exists {
				perms = "lrw-r--r--" // link-like for unmaterialized
				typeStr = "?file"
			}

			// Get file info for timestamp
			timestamp := "-               "
			realPath, err := s.navigator.ResolvePath(filepath.Join(path, entry.Name))
			if err == nil {
				if info, err := os.Stat(realPath); err == nil {
					timestamp = info.ModTime().Format("2006-01-02 15:04")
				}
			}

			fmt.Printf("%s  %s  %s  %s\n", perms, timestamp, typeStr, vfs.ColorEntry(entry))
		}
	} else {
		// Columnar display
		s.printColumns(filtered)
	}
}

// printColumns prints entries in columns like Unix ls (vertical arrangement)
func (s *Shell) printColumns(entries []vfs.DirEntry) {
	if len(entries) == 0 {
		return
	}

	// Calculate column width based on longest entry name
	maxWidth := 0
	for _, entry := range entries {
		displayName := entry.Name
		if entry.IsDir {
			displayName += "/"
		}
		width := len(displayName)
		if width > maxWidth {
			maxWidth = width
		}
	}

	// Add padding
	maxWidth += 2

	// Get terminal width (default 80)
	termWidth := 80

	// Calculate number of columns
	numCols := termWidth / maxWidth
	if numCols < 1 {
		numCols = 1
	}

	// Calculate number of rows needed
	numRows := (len(entries) + numCols - 1) / numCols

	// Print entries in column-major order (fill columns top to bottom)
	for row := 0; row < numRows; row++ {
		for col := 0; col < numCols; col++ {
			idx := col*numRows + row
			if idx >= len(entries) {
				break
			}

			entry := entries[idx]
			coloredName := vfs.ColorEntry(entry)
			fmt.Print(coloredName)

			// Calculate padding
			displayLen := len(entry.Name)
			if entry.IsDir {
				displayLen++
			}
			padding := maxWidth - displayLen

			// Add padding if not last column
			if col < numCols-1 && idx+numRows < len(entries) {
				fmt.Print(strings.Repeat(" ", padding))
			}
		}
		fmt.Println()
	}
}

// getPrompt returns the current prompt
func (s *Shell) getPrompt() string {
	// Get the real working directory (where the user actually is)
	realPath := s.navigator.GetRealPath()

	// Convert to home-relative path if possible
	home := os.Getenv("HOME")
	if home != "" && strings.HasPrefix(realPath, home) {
		realPath = "~" + realPath[len(home):]
	}

	// Check if current directory contains a .jql file
	promptColor := "\033[36m" // cyan
	entries, err := s.navigator.ListDir(".")
	if err == nil {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name, ".jql") {
				promptColor = "\033[1;36m" // bright cyan
				break
			}
		}
	}

	// Colorize prompt: cyan (or bright cyan if .jql exists) for path, white for >
	return fmt.Sprintf("%s%s\033[0m > ", promptColor, realPath)
}

// showHelp shows help message
func (s *Shell) showHelp() {
	fmt.Println("JiraFS Shell - Navigate Jira like a filesystem")
	fmt.Println()
	fmt.Println("Built-in commands:")
	fmt.Println("  cd <path>        Change directory")
	fmt.Println("  ls [path]        List directory contents")
	fmt.Println("  pwd              Print working directory")
	fmt.Println("  mkdir <path>     Create directory")
	fmt.Println("  help             Show this help")
	fmt.Println("  exit, quit       Exit shell")
	fmt.Println()
	fmt.Println("Issue commands (when in an issue folder):")
	fmt.Println("  info             Display issue information")
	fmt.Println("  description      Display issue description")
	fmt.Println("  comments         Display issue comments")
	fmt.Println("  transitions      Display status transition history")
	fmt.Println("  links            Display issue links")
	fmt.Println("  attachments      Display issue attachments")
	fmt.Println("  open             Open issue in browser")
	fmt.Println()
	fmt.Println("Directory commands:")
	fmt.Println("  issues           List all issues in current directory")
	fmt.Println("  open             Open JQL query in browser (if .jql file exists)")
	fmt.Println()
	fmt.Println("All other commands are passed to the system shell.")
	fmt.Println("You can use pipes and standard Unix tools.")
	fmt.Println()
	fmt.Println("Create a .jql file with a JQL query to populate issues.")
	fmt.Println("Execute .jql files directly: ./query.jql | jq")
}

// executeIssueCommand executes issue-specific display commands
func (s *Shell) executeIssueCommand(cmd string, args []string) {
	// Get current directory name to determine issue key
	realPath := s.navigator.GetRealPath()
	issueKey := filepath.Base(realPath)

	// Check if we're in an issue directory (contains a dash)
	if !strings.Contains(issueKey, "-") {
		fmt.Fprintf(os.Stderr, "%s: not in an issue directory\n", cmd)
		return
	}

	switch cmd {
	case "links":
		s.showLinks(realPath, issueKey)
		return
	case "attachments":
		s.showAttachments(realPath, issueKey)
		return
	case "description":
		s.showDescription(realPath, issueKey)
		return
	case "info":
		s.showInfo(realPath, issueKey)
		return
	case "comments":
		s.showComments(realPath, issueKey)
		return
	case "transitions":
		s.showTransitions(realPath, issueKey)
		return
	}
}

// executeIssueCommandWithPipe executes issue command and pipes output to bash command
func (s *Shell) executeIssueCommandWithPipe(line string) {
	// Split by pipe
	parts := strings.SplitN(line, "|", 2)
	if len(parts) != 2 {
		fmt.Fprintf(os.Stderr, "Invalid pipe command\n")
		return
	}

	issueCmd := strings.TrimSpace(parts[0])
	bashCmd := strings.TrimSpace(parts[1])

	// Get current directory name to determine issue key
	realPath := s.navigator.GetRealPath()
	issueKey := filepath.Base(realPath)

	// Check if we're in an issue directory (contains a dash)
	if !strings.Contains(issueKey, "-") {
		fmt.Fprintf(os.Stderr, "%s: not in an issue directory\n", issueCmd)
		return
	}

	// Capture output of issue command
	var buf bytes.Buffer
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	// Execute issue command
	cmdParts := strings.Fields(issueCmd)
	if len(cmdParts) > 0 {
		s.executeIssueCommand(cmdParts[0], cmdParts[1:])
	}

	// Restore stdout and get captured output
	w.Close()
	os.Stdout = oldStdout
	io.Copy(&buf, r)

	// Execute bash command with captured output as stdin
	cmd := exec.Command("bash", "-c", bashCmd)
	cmd.Stdin = &buf
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
}

// executeOpen opens Jira issue or JQL query in browser
func (s *Shell) executeOpen(args []string) {
	// Get Jira URL from client config
	jiraURL := s.navigator.GetJiraURL()
	if jiraURL == "" {
		fmt.Fprintf(os.Stderr, "open: Jira URL not configured\n")
		return
	}

	// Remove trailing slash from Jira URL
	jiraURL = strings.TrimSuffix(jiraURL, "/")

	realPath := s.navigator.GetRealPath()
	issueKey := filepath.Base(realPath)

	var targetURL string

	// Check if we're in an issue directory (contains a dash)
	if strings.Contains(issueKey, "-") {
		// Open issue in browser
		targetURL = fmt.Sprintf("%s/browse/%s", jiraURL, issueKey)
	} else {
		// Check for .jql file in current directory
		entries, err := s.navigator.ListDir(".")
		if err != nil {
			fmt.Fprintf(os.Stderr, "open: %v\n", err)
			return
		}

		var jqlFile string
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name, ".jql") {
				jqlFile = entry.Name
				break
			}
		}

		if jqlFile == "" {
			fmt.Fprintf(os.Stderr, "open: not in an issue directory and no .jql file found\n")
			return
		}

		// Read JQL file
		jqlPath := filepath.Join(realPath, jqlFile)
		content, err := os.ReadFile(jqlPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "open: failed to read .jql file: %v\n", err)
			return
		}

		jqlQuery := strings.TrimSpace(string(content))
		if jqlQuery == "" {
			fmt.Fprintf(os.Stderr, "open: .jql file is empty\n")
			return
		}

		// URL encode the JQL query
		encodedJQL := url.QueryEscape(jqlQuery)
		targetURL = fmt.Sprintf("%s/issues/?jql=%s", jiraURL, encodedJQL)
	}

	// Open URL in browser based on OS
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", targetURL)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", targetURL)
	default:
		cmd = exec.Command("xdg-open", targetURL)
	}

	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "open: failed to open browser: %v\n", err)
		return
	}

	fmt.Printf("Opening: %s\n", targetURL)
}
