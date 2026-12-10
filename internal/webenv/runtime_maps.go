package webenv

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

func snapshotsEqual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for path, body := range a {
		if !bytes.Equal(body, b[path]) {
			return false
		}
	}
	return true
}

func changedPaths(before, after map[string][]byte) []string {
	seen := map[string]bool{}
	for path := range before {
		seen[path] = true
	}
	for path := range after {
		seen[path] = true
	}
	out := []string{}
	for path := range seen {
		if !bytes.Equal(before[path], after[path]) {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// syncRuntimeMaps applies existing map and ACL files without creating a new
// HAProxy worker. Any config, file-set or value outside this safe subset is
// left for the normal validated hot reload.
func (e *Env) syncRuntimeMaps(ctx context.Context, before, after map[string][]byte) (bool, error) {
	for name, body := range after {
		rel, err := filepath.Rel(e.EdgeDir(), name)
		if err == nil && strings.HasPrefix(rel, "maps/custom/") && !bytes.Equal(before[name], body) {
			return false, nil
		}
	}
	if _, err := os.Stat(e.adminSock()); err != nil {
		return false, nil
	}
	changed := changedPaths(before, after)
	if len(changed) == 0 {
		return true, nil
	}
	for _, path := range changed {
		rel, err := filepath.Rel(e.EdgeDir(), path)
		if err != nil || strings.HasPrefix(rel, "..") || before[path] == nil || after[path] == nil {
			return false, nil
		}
		if !strings.HasPrefix(rel, "maps/") || !(strings.HasSuffix(rel, ".map") || strings.HasSuffix(rel, ".lst")) {
			return false, nil
		}
		for _, body := range [][]byte{before[path], after[path]} {
			for _, line := range strings.Split(string(body), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if strings.HasSuffix(rel, ".map") {
					fields := strings.Fields(line)
					if len(fields) != 2 || !runtimeValueSafe(fields[0]) || !runtimeValueSafe(fields[1]) {
						return false, nil
					}
				} else if !runtimeValueSafe(line) {
					return false, nil
				}
			}
		}
	}
	for _, path := range changed {
		var err error
		if strings.HasSuffix(path, ".map") {
			err = e.pushMap(ctx, path, parseRuntimeMap(before[path]), parseRuntimeMap(after[path]))
		} else {
			err = e.pushList(ctx, path, runtimeLines(after[path]))
		}
		if err != nil {
			return true, err
		}
	}
	return true, nil
}

func runtimeValueSafe(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || r == '\\' || r == '\'' || r == '"' || unicode.IsControl(r) {
			return false
		}
	}
	return s != ""
}

func runtimeLines(body []byte) []string {
	out := []string{}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func parseRuntimeMap(body []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 2 {
			out[fields[0]] = fields[1]
		}
	}
	return out
}

// Always stage a complete map: prepare creates an empty version, and set
// cannot add missing keys. A partial delta could lose untouched policy rows.
func (e *Env) pushMap(ctx context.Context, path string, old, next map[string]string) error {
	return e.pushMapSnapshot(ctx, path, next)
}
