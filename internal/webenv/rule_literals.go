package webenv

import (
	"errors"
	"strings"
)

var ErrCustomLiteral = errors.New("customrules.invalid_literal")

// RuleValue preserves ordinary visual-editor text. Cloudflare literal parsing
// is explicit, so old patterns are never decoded a second time on upgrade.
func RuleValue(value, syntax string, regex bool) (string, error) {
	if syntax == "" || syntax == "plain" {
		return value, nil
	}
	if syntax != "cloudflare" || len(value) > 2048 {
		return "", ErrCustomLiteral
	}
	if strings.HasPrefix(value, "r") {
		i := 1
		for i < len(value) && value[i] == '#' {
			i++
		}
		hashes := i - 1
		if hashes > 255 || i >= len(value) || value[i] != '"' {
			return "", ErrCustomLiteral
		}
		end := "\"" + strings.Repeat("#", hashes)
		rest := value[i+1:]
		at := strings.Index(rest, end)
		if at < 0 || at+len(end) != len(rest) {
			return "", ErrCustomLiteral
		}
		return rest[:at], nil
	}
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return "", ErrCustomLiteral
	}
	body := value[1 : len(value)-1]
	var out strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '"' {
			return "", ErrCustomLiteral
		}
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		i++
		if i >= len(body) {
			return "", ErrCustomLiteral
		}
		next := body[i]
		if next == '"' {
			out.WriteByte('"')
			continue
		}
		if next == '\\' && !regex {
			out.WriteByte('\\')
			continue
		}
		if !regex {
			return "", ErrCustomLiteral
		}
		// Quoted regex RHS uses regex escaping, rather than JSON/basic escaping.
		out.WriteByte('\\')
		out.WriteByte(next)
	}
	return out.String(), nil
}
