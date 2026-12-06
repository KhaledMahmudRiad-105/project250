package main

import (
	"bufio"
	"os"
	"strings"
)

// loadEnvFile reads KEY=VALUE lines from a .env file (if it exists).
// Variables already set in the real environment win over the file.
func loadEnvFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return // no .env file is fine
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}
