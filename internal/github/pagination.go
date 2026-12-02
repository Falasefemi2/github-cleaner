package github

import (
	"net/url"
	"strconv"
	"strings"
)

// nextPageFromLink extracts the page number from a GitHub Link header's
// rel="next" entry. GitHub may omit the Link header entirely, in which case
// the caller falls back to page+1 while full pages keep arriving.
func nextPageFromLink(header string) (int, bool) {
	for _, part := range strings.Split(header, ",") {
		segments := strings.Split(part, ";")
		if len(segments) < 2 {
			continue
		}

		isNext := false
		for _, param := range segments[1:] {
			param = strings.TrimSpace(param)
			if param == `rel="next"` || param == "rel=next" {
				isNext = true
				break
			}
		}
		if !isNext {
			continue
		}

		rawURL := strings.TrimSpace(segments[0])
		rawURL = strings.TrimPrefix(rawURL, "<")
		rawURL = strings.TrimSuffix(rawURL, ">")
		u, err := url.Parse(rawURL)
		if err != nil {
			continue
		}
		page, err := strconv.Atoi(u.Query().Get("page"))
		if err != nil || page < 1 {
			continue
		}
		return page, true
	}
	return 0, false
}
