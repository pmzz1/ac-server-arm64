package trackid

import (
	"regexp"
	"strings"
)

var cspPrefixRe = regexp.MustCompile(`^csp/\d+/\.\./`)

// StripCSP removes leading AssettoServer/CSP version traversal prefixes such as
// "csp/2651/../" and trims leading/trailing slashes and spaces.
func StripCSP(track string) string {
	s := strings.TrimSpace(strings.ReplaceAll(track, "\\", "/"))
	s = strings.TrimLeft(s, "/")
	for cspPrefixRe.MatchString(s) {
		s = cspPrefixRe.ReplaceAllString(s, "")
		s = strings.TrimLeft(s, "/")
	}
	return strings.Trim(s, "/")
}

// Make builds a canonical AC Hub track ID ("track|layout" or "track") from
// separate track and layout fields, stripping any CSP prefix from track.
func Make(track, layout string) string {
	t := StripCSP(track)
	l := strings.TrimSpace(layout)
	if t == "" {
		return ""
	}
	if l != "" {
		return t + "|" + l
	}
	return t
}

// NormalizeID normalizes an existing track ID ("track" or "track|layout") by
// stripping any "csp/<ver>/../" prefix on the track component while preserving layout.
func NormalizeID(id string) string {
	s := strings.TrimSpace(strings.ReplaceAll(id, "\\", "/"))
	if s == "" {
		return ""
	}
	if idx := strings.Index(s, "|"); idx >= 0 {
		t := StripCSP(s[:idx])
		l := strings.TrimSpace(s[idx+1:])
		if t == "" {
			return ""
		}
		if l != "" {
			return t + "|" + l
		}
		return t
	}
	return StripCSP(s)
}

// Split returns the normalized (track, layout) pair from a track ID.
func Split(id string) (string, string) {
	norm := NormalizeID(id)
	if idx := strings.Index(norm, "|"); idx >= 0 {
		return norm[:idx], norm[idx+1:]
	}
	return norm, ""
}
