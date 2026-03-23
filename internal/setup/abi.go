package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ValidateABIJSON checks that data is valid JSON and unmarshals to a JSON array (ABI fragment list).
func ValidateABIJSON(data []byte) error {
	data = []byte(strings.TrimSpace(string(data)))
	if len(data) == 0 {
		return fmt.Errorf("abi json is empty")
	}
	var fragments []json.RawMessage
	if err := json.Unmarshal(data, &fragments); err != nil {
		return fmt.Errorf("abi must be a JSON array: %w", err)
	}
	if len(fragments) == 0 {
		return fmt.Errorf("abi array is empty")
	}
	return nil
}

// ReadABIFile reads and validates an ABI JSON file.
func ReadABIFile(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read abi file: %w", err)
	}
	if err := ValidateABIJSON(data); err != nil {
		return "", err
	}
	return string(data), nil
}
