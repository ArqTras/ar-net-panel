// +build ignore

// generate.go - Build script to generate i18n files from shared catalogs
// Run with: go run messages/generate.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	// Read English catalog
	enCatalogData, err := os.ReadFile("messages/catalog.json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading catalog.json: %v\n", err)
		os.Exit(1)
	}

	var enCatalog map[string]any
	if err := json.Unmarshal(enCatalogData, &enCatalog); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing catalog.json: %v\n", err)
		os.Exit(1)
	}

	// Read Polish catalog
	plCatalogData, err := os.ReadFile("messages/catalog.pl.json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading catalog.pl.json: %v\n", err)
		os.Exit(1)
	}

	var plCatalog map[string]any
	if err := json.Unmarshal(plCatalogData, &plCatalog); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing catalog.pl.json: %v\n", err)
		os.Exit(1)
	}

	// Flatten catalogs to key-value pairs
	enFlat := flattenCatalog(enCatalog, "")
	plFlat := flattenCatalog(plCatalog, "")

	// Generate Go JSON (for go-i18n) - English
	writeJSON("src/server/internal/i18n/active.en.json", enFlat)

	// Generate Polish JSON (for go-i18n)
	writeJSON("src/server/internal/i18n/active.pl.json", plFlat)

	// Generate frontend JSON - English
	frontendEN := convertToFrontendFormat(enFlat)
	writeJSON("src/server/web/static/locales/en.json", frontendEN)

	// Generate frontend JSON - Polish
	frontendPL := convertToFrontendFormat(plFlat)
	writeJSON("src/server/web/static/locales/pl.json", frontendPL)

	fmt.Println("Generated i18n files successfully!")
	fmt.Println("- src/server/internal/i18n/active.en.json")
	fmt.Println("- src/server/internal/i18n/active.pl.json")
	fmt.Println("- src/server/web/static/locales/en.json")
	fmt.Println("- src/server/web/static/locales/pl.json")
}

func convertToFrontendFormat(flat map[string]string) map[string]string {
	result := make(map[string]string)
	for k, v := range flat {
		// Convert Go template syntax {{.Count}} to i18next syntax {{count}}
		result[k] = strings.ReplaceAll(v, "{{.Count}}", "{{count}}")
		result[k] = strings.ReplaceAll(result[k], "{{.Current}}", "{{current}}")
		result[k] = strings.ReplaceAll(result[k], "{{.Total}}", "{{total}}")
		result[k] = strings.ReplaceAll(result[k], "{{.From}}", "{{from}}")
		result[k] = strings.ReplaceAll(result[k], "{{.To}}", "{{to}}")
	}
	return result
}

func flattenCatalog(m map[string]any, prefix string) map[string]string {
	result := make(map[string]string)
	for k, v := range m {
		key := prefix + k
		if subMap, ok := v.(map[string]any); ok {
			// Recurse into nested objects
			for subK, subV := range flattenCatalog(subMap, key+".") {
				result[subK] = subV
			}
		} else if str, ok := v.(string); ok {
			result[key] = str
		}
	}
	return result
}

func writeJSON(path string, data map[string]string) {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating directory %s: %v\n", dir, err)
		os.Exit(1)
	}

	// Marshal with indentation
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling JSON for %s: %v\n", path, err)
		os.Exit(1)
	}

	if err := os.WriteFile(path, jsonData, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", path, err)
		os.Exit(1)
	}
}