package handlers

import (
	"errors"
	"fmt"
	"strings"
)

func parseCommaSeparatedPathIDs(raw string, max int) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("missing id")
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))

	for _, p := range parts {
		id := strings.TrimSpace(p)
		if id == "" {
			return nil, errors.New("invalid id")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if max > 0 && len(out) > max {
			return nil, fmt.Errorf("too many ids (max %d)", max)
		}
	}

	return out, nil
}
