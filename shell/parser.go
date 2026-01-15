package shell

import (
	"strings"
)

// Command represents a parsed command
type Command struct {
	Program string
	Args    []string
	Next    *Command // For piping
}

// ParseCommand parses a command line with support for pipes
func ParseCommand(line string) (*Command, error) {
	// Split by pipes
	parts := strings.Split(line, "|")

	var root *Command
	var current *Command

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Split into program and args
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}

		cmd := &Command{
			Program: fields[0],
			Args:    fields[1:],
		}

		if root == nil {
			root = cmd
			current = cmd
		} else {
			current.Next = cmd
			current = cmd
		}
	}

	return root, nil
}
