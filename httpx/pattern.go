package httpx

import (
	"net/url"
	"strings"
)

// Replaces the variable segments of pattern with values, in order.
//
// pattern names its variable segments in braces, in the form [net/http.ServeMux]
// accepts, such as "/images/{image}". Each value is escaped as a single path
// segment. A variable segment without a value becomes empty, and values beyond
// the variable segments are ignored.
func ExpandPath(pattern string, values ...string) string {
	segments := strings.Split(pattern, "/")
	next := 0
	for i, s := range segments {
		if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
			continue
		}
		segments[i] = ""
		if next < len(values) {
			segments[i] = url.PathEscape(values[next])
		}
		next++
	}
	return strings.Join(segments, "/")
}
