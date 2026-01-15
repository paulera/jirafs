package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"jirafs/jira"
	"jirafs/shell"
	"jirafs/vfs"

	"github.com/joho/godotenv"
)

const version = "0.2.0"

func main() {
	// Parse command line flags
	commandStr := flag.String("c", "", "Execute command(s) and exit")
	flag.Parse()
	// Load .env from current directory
	if err := godotenv.Load(); err != nil {
		// .env is optional - env vars might be set already
	}

	// Load Jira configuration
	config, err := jira.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("Failed to load Jira configuration: %v\n", err)
	}

	// Create Jira client
	client := jira.NewClient(config)

	// Get current working directory
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get current directory: %v\n", err)
	}

	// Create navigator
	navigator := vfs.NewNavigator(client, cwd)

	// If -c flag is provided, execute command and exit
	if *commandStr != "" {
		sh, err := shell.NewShell(navigator)
		if err != nil {
			log.Fatalf("Failed to create shell: %v\n", err)
		}
		if err := sh.ExecuteString(*commandStr); err != nil {
			log.Fatalf("Command error: %v\n", err)
		}
		return
	}

	// Welcome message
	fmt.Printf("JiraFS v%s - Interactive Jira Shell\n", version)
	fmt.Printf("Working directory: %s\n", cwd)
	fmt.Printf("Jira URL: %s\n", config.URL)
	fmt.Printf("Type 'help' for commands, 'exit' to quit\n\n")

	// Start interactive shell
	sh, err := shell.NewShell(navigator)
	if err != nil {
		log.Fatalf("Failed to create shell: %v\n", err)
	}

	if err := sh.Run(); err != nil {
		log.Fatalf("Shell error: %v\n", err)
	}
}
