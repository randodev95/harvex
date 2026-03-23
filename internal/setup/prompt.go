package setup

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{
		in:  bufio.NewReader(in),
		out: out,
	}
}

func (p *Prompter) AskString(label, def string, required bool) (string, error) {
	for {
		if def == "" {
			_, _ = fmt.Fprintf(p.out, "%s: ", label)
		} else {
			_, _ = fmt.Fprintf(p.out, "%s [%s]: ", label, def)
		}
		raw, err := p.in.ReadString('\n')
		if err != nil {
			return "", err
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			raw = def
		}
		if required && raw == "" {
			_, _ = fmt.Fprintln(p.out, "value is required")
			continue
		}
		return raw, nil
	}
}

func (p *Prompter) AskInt(label string, def int, min int) (int, error) {
	for {
		s, err := p.AskString(label, strconv.Itoa(def), true)
		if err != nil {
			return 0, err
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < min {
			_, _ = fmt.Fprintf(p.out, "enter number >= %d\n", min)
			continue
		}
		return n, nil
	}
}

func (p *Prompter) AskBool(label string, def bool) (bool, error) {
	defText := "n"
	if def {
		defText = "y"
	}
	for {
		s, err := p.AskString(label+" (y/n)", defText, true)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "y", "yes", "true", "1":
			return true, nil
		case "n", "no", "false", "0":
			return false, nil
		default:
			_, _ = fmt.Fprintln(p.out, "enter y or n")
		}
	}
}

func NormalizeAddress(addr string) string {
	return strings.ToLower(strings.TrimSpace(addr))
}

func IsLikelyEVMAddress(addr string) bool {
	addr = NormalizeAddress(addr)
	if len(addr) != 42 || !strings.HasPrefix(addr, "0x") {
		return false
	}
	for _, r := range addr[2:] {
		if !unicode.IsDigit(r) && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
