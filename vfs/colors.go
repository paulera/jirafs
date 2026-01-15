package vfs

import (
	"fmt"
	"os"
	"strings"
)

const (
	colorReset   = "\033[0m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorBlue    = "\033[34m"
	colorCyan    = "\033[36m"
	colorMagenta = "\033[35m"
	colorBold    = "\033[1m"
)

// ColorEntry colorizes a directory entry for display
func ColorEntry(entry DirEntry) string {
	name := entry.Name

	// Hidden files (starting with .)
	if strings.HasPrefix(name, ".") && name != "." && name != ".." {
		return name // No special color for hidden files in this implementation
	}

	// Directories
	if entry.IsDir {
		return colorBlue + colorBold + name + "/" + colorReset
	}

	// Executable files (.jql)
	if entry.IsExec || strings.HasSuffix(name, ".jql") {
		return colorGreen + name + colorReset
	}

	// Not yet materialized (broken link color)
	if !entry.Exists {
		return colorRed + colorBold + name + colorReset
	}

	// Regular files
	return name
}

// GetLSColors parses LS_COLORS environment variable
func GetLSColors() map[string]string {
	colors := make(map[string]string)
	lsColors := os.Getenv("LS_COLORS")

	// Return defaults
	if lsColors == "" {
		return map[string]string{
			"di": "01;34", // directory
			"ex": "01;32", // executable
			"ln": "01;36", // symlink
			"or": "01;31", // orphaned link
		}
	}

	// Parse LS_COLORS
	parts := strings.Split(lsColors, ":")
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			colors[kv[0]] = kv[1]
		}
	}

	return colors
}

// FormatWithANSI formats text with ANSI color code
func FormatWithANSI(text, ansiCode string) string {
	if ansiCode == "" {
		return text
	}
	return fmt.Sprintf("\033[%sm%s%s", ansiCode, text, colorReset)
}
