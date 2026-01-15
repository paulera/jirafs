package shell

import (
	"fmt"
	"io"
	"jirafs/vfs"
	"os"
	"os/exec"
	"strings"
)

// Executor executes commands
type Executor struct {
	navigator *vfs.Navigator
}

// NewExecutor creates a new executor
func NewExecutor(navigator *vfs.Navigator) *Executor {
	return &Executor{
		navigator: navigator,
	}
}

// Execute executes a command
func (e *Executor) Execute(cmd *Command) error {
	// Check if it's a .jql file execution
	if strings.HasSuffix(cmd.Program, ".jql") {
		return e.executeJQL(cmd)
	}

	// Execute as pipeline
	return e.executePipeline(cmd)
}

// executeJQL executes a .jql file
func (e *Executor) executeJQL(cmd *Command) error {
	// Resolve .jql file path
	realPath, err := e.navigator.ResolvePath(cmd.Program)
	if err != nil {
		return err
	}

	// Read JQL from file
	jqlBytes, err := os.ReadFile(realPath)
	if err != nil {
		return err
	}

	// Execute JQL query
	result, err := e.navigator.ExecuteJQL(string(jqlBytes))
	if err != nil {
		return err
	}

	// If there's a next command in the pipeline, pipe to it
	if cmd.Next != nil {
		return e.pipeToCommand(strings.NewReader(result), cmd.Next)
	}

	// Otherwise, print result
	fmt.Print(result)
	return nil
}

// executePipeline executes a command pipeline
func (e *Executor) executePipeline(cmd *Command) error {
	if cmd == nil {
		return nil
	}

	// Resolve paths in arguments
	resolvedArgs, err := e.resolveArgs(cmd.Args)
	if err != nil {
		return err
	}

	// Create command
	execCmd := exec.Command(cmd.Program, resolvedArgs...)

	// If there's a next command, pipe to it
	if cmd.Next != nil {
		stdout, err := execCmd.StdoutPipe()
		if err != nil {
			return err
		}

		execCmd.Stderr = os.Stderr

		if err := execCmd.Start(); err != nil {
			return err
		}

		// Execute next command with piped input
		if err := e.pipeToCommand(stdout, cmd.Next); err != nil {
			execCmd.Wait()
			return err
		}

		return execCmd.Wait()
	}

	// No piping, just execute
	execCmd.Stdout = os.Stdout
	execCmd.Stderr = os.Stderr
	execCmd.Stdin = os.Stdin

	return execCmd.Run()
}

// pipeToCommand pipes input to a command
func (e *Executor) pipeToCommand(input io.Reader, cmd *Command) error {
	// Resolve paths in arguments
	resolvedArgs, err := e.resolveArgs(cmd.Args)
	if err != nil {
		return err
	}

	// Create command
	execCmd := exec.Command(cmd.Program, resolvedArgs...)
	execCmd.Stdin = input
	execCmd.Stderr = os.Stderr

	// If there's a next command, continue the pipeline
	if cmd.Next != nil {
		stdout, err := execCmd.StdoutPipe()
		if err != nil {
			return err
		}

		if err := execCmd.Start(); err != nil {
			return err
		}

		if err := e.pipeToCommand(stdout, cmd.Next); err != nil {
			execCmd.Wait()
			return err
		}

		return execCmd.Wait()
	}

	// End of pipeline
	execCmd.Stdout = os.Stdout
	return execCmd.Run()
}

// resolveArgs resolves file paths in arguments and materializes if needed
func (e *Executor) resolveArgs(args []string) ([]string, error) {
	resolved := make([]string, len(args))

	for i, arg := range args {
		// Check if it looks like a file path
		if strings.Contains(arg, "/") || !strings.HasPrefix(arg, "-") {
			// Try to resolve it
			if realPath, err := e.navigator.ResolvePath(arg); err == nil {
				// Skip materialization for .jql files and other non-Jira files
				if !strings.HasSuffix(realPath, ".jql") && !strings.HasSuffix(realPath, ".cache") {
					// Materialize if needed (only for .info, .comments, .transitions)
					if err := e.navigator.MaterializeIfNeeded(realPath); err != nil {
						return nil, fmt.Errorf("failed to materialize %s: %w", arg, err)
					}
				}
				resolved[i] = realPath
				continue
			}
		}

		// Not a file path, use as-is
		resolved[i] = arg
	}

	return resolved, nil
}
