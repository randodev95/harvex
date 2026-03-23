package rpc

import (
	"strings"
)

const (
	AccountKindEOA      = "eoa"
	AccountKindContract = "contract"
)

// ClassifyAccountFromCode classifies an address using eth_getCode result (hex bytecode or empty).
func ClassifyAccountFromCode(codeHex string) string {
	s := strings.TrimSpace(strings.ToLower(codeHex))
	s = strings.TrimPrefix(s, "0x")
	if s == "" {
		return AccountKindEOA
	}
	for _, r := range s {
		if r != '0' {
			return AccountKindContract
		}
	}
	return AccountKindEOA
}
