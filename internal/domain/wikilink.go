package domain

import (
	"sort"
	"strings"
)

// Wiki links are derived content references inside note bodies:
// [[Title]] or [[Title|display text]]. They are never persisted as graph
// relations; the projection is recomputed from bodies on read.

type WikiLinkStatus string

const (
	WikiLinkResolved  WikiLinkStatus = "resolved"
	WikiLinkMissing   WikiLinkStatus = "missing"
	WikiLinkAmbiguous WikiLinkStatus = "ambiguous"
)

// WikiLinkRef is one parsed occurrence with byte offsets into the source body
// so rename rewrites can replace just that span.
type WikiLinkRef struct {
	Target   string
	Alias    string
	HasAlias bool
	Label    string
	Start    int
	End      int
}

// WikiLink is the resolved derived projection exposed by the graph snapshot.
type WikiLink struct {
	FromID string         `json:"from_id"`
	Target string         `json:"target"`
	Label  string         `json:"label"`
	ToID   string         `json:"to_id,omitempty"`
	Status WikiLinkStatus `json:"status"`
}

// NormalizeWikiTarget trims and collapses internal whitespace.
func NormalizeWikiTarget(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

func foldWikiTitle(title string) string {
	return strings.ToLower(NormalizeWikiTarget(title))
}

// ParseWikiLinks scans body for wiki-link syntax, skipping fenced code blocks
// and inline code spans. Spans include the surrounding [[...]] delimiters.
func ParseWikiLinks(body string) []WikiLinkRef {
	out := make([]WikiLinkRef, 0)
	inFence := false
	lineStart := 0
	for lineStart <= len(body) {
		lineEnd := len(body)
		next := -1
		if idx := strings.IndexByte(body[lineStart:], '\n'); idx >= 0 {
			lineEnd = lineStart + idx
			next = lineEnd + 1
		}
		line := body[lineStart:lineEnd]
		if strings.HasSuffix(line, "\r") {
			line = line[:len(line)-1]
		}
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
		} else if !inFence {
			scanWikiLine(body, lineStart, len(line), &out)
		}
		if next < 0 {
			break
		}
		lineStart = next
	}
	return out
}

func scanWikiLine(body string, lineStart, lineLen int, out *[]WikiLinkRef) {
	line := body[lineStart : lineStart+lineLen]
	for i := 0; i < lineLen; {
		if line[i] == '`' {
			run := 1
			for i+run < lineLen && line[i+run] == '`' {
				run++
			}
			if close := findBacktickRun(line, i+run, run); close >= 0 {
				i = close + run
				continue
			}
			i += run
			continue
		}
		if i+1 >= lineLen || line[i] != '[' || line[i+1] != '[' {
			i++
			continue
		}
		body := line[i+2:]
		nested := strings.Index(body, "[[")
		close := strings.Index(body, "]]")
		if close < 0 {
			return
		}
		if nested >= 0 && nested < close {
			i = i + 2 + nested
			continue
		}
		innerStart := i + 2
		innerEnd := innerStart + close
		content := line[innerStart:innerEnd]
		ref, ok := parseWikiInner(content)
		if !ok {
			i = innerEnd + 2
			continue
		}
		ref.Start = lineStart + i
		ref.End = lineStart + innerEnd + 2
		*out = append(*out, ref)
		i = innerEnd + 2
	}
}

func findBacktickRun(line string, from, run int) int {
	for i := from; i+run <= len(line); i++ {
		if line[i] != '`' {
			continue
		}
		n := 1
		for i+n < len(line) && line[i+n] == '`' {
			n++
		}
		if n == run {
			return i
		}
		i += n - 1
	}
	return -1
}

func parseWikiInner(content string) (WikiLinkRef, bool) {
	targetPart := content
	aliasPart := ""
	hasAlias := false
	if idx := strings.IndexByte(content, '|'); idx >= 0 {
		targetPart = content[:idx]
		aliasPart = strings.TrimSpace(content[idx+1:])
		hasAlias = aliasPart != ""
	}
	target := NormalizeWikiTarget(targetPart)
	if target == "" {
		return WikiLinkRef{}, false
	}
	label := target
	if hasAlias {
		label = aliasPart
	}
	return WikiLinkRef{Target: target, Alias: aliasPart, HasAlias: hasAlias, Label: label}, true
}

// ResolveWikiTarget resolves a target against live notes. Exact-case matches
// win over case-insensitive ones; duplicate matches are ambiguous.
func ResolveWikiTarget(rawTarget string, notes []*Note) (string, WikiLinkStatus) {
	target := NormalizeWikiTarget(rawTarget)
	if target == "" {
		return "", WikiLinkMissing
	}
	folded := strings.ToLower(target)
	ids := make(map[string]bool)
	var exact, foldedMatches []string
	for _, n := range notes {
		if n == nil || n.IsDeleted() || ids[n.ID] {
			continue
		}
		ids[n.ID] = true
		title := NormalizeWikiTarget(n.Title)
		if title == target {
			exact = append(exact, n.ID)
		}
		if strings.ToLower(title) == folded {
			foldedMatches = append(foldedMatches, n.ID)
		}
	}
	sort.Strings(exact)
	sort.Strings(foldedMatches)
	candidates := exact
	if len(candidates) == 0 {
		candidates = foldedMatches
	}
	switch len(candidates) {
	case 0:
		return "", WikiLinkMissing
	case 1:
		return candidates[0], WikiLinkResolved
	default:
		return "", WikiLinkAmbiguous
	}
}

// ResolveWikiLinks projects all wiki links in live notes. Duplicate
// (from, target, label) occurrences are collapsed; output is sorted.
func ResolveWikiLinks(notes []*Note) []WikiLink {
	sorted := append([]*Note(nil), notes...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i] == nil {
			return false
		}
		if sorted[j] == nil {
			return true
		}
		return sorted[i].ID < sorted[j].ID
	})
	out := make([]WikiLink, 0)
	seen := make(map[string]bool)
	for _, n := range sorted {
		if n == nil || n.IsDeleted() {
			continue
		}
		for _, ref := range ParseWikiLinks(n.Body) {
			key := n.ID + "\x00" + ref.Target + "\x00" + ref.Label
			if seen[key] {
				continue
			}
			seen[key] = true
			toID, status := ResolveWikiTarget(ref.Target, notes)
			out = append(out, WikiLink{
				FromID: n.ID,
				Target: ref.Target,
				Label:  ref.Label,
				ToID:   toID,
				Status: status,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FromID != out[j].FromID {
			return out[i].FromID < out[j].FromID
		}
		if out[i].Target != out[j].Target {
			return out[i].Target < out[j].Target
		}
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return out[i].ToID < out[j].ToID
	})
	return out
}

// RewriteWikiLinks replaces the given parsed spans with links to newTitle,
// preserving each link's display alias. Refs must have been parsed from body.
func RewriteWikiLinks(body string, refs []WikiLinkRef, newTitle string) string {
	title := NormalizeWikiTarget(newTitle)
	if title == "" || len(refs) == 0 {
		return body
	}
	ordered := append([]WikiLinkRef(nil), refs...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Start > ordered[j].Start })
	for _, ref := range ordered {
		if ref.Start < 0 || ref.End > len(body) || ref.Start >= ref.End {
			continue
		}
		replacement := "[[" + title + "]]"
		if ref.HasAlias {
			replacement = "[[" + title + "|" + ref.Alias + "]]"
		}
		body = body[:ref.Start] + replacement + body[ref.End:]
	}
	return body
}
