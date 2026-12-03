package github

import "testing"

func TestNextPageFromLink(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   int
		ok     bool
	}{
		{
			name:   "next and last",
			header: `<https://api.github.com/user/repos?page=2&per_page=100>; rel="next", <https://api.github.com/user/repos?page=9&per_page=100>; rel="last"`,
			want:   2,
			ok:     true,
		},
		{
			name:   "only last",
			header: `<https://api.github.com/user/repos?page=9>; rel="last"`,
			ok:     false,
		},
		{
			name:   "unquoted rel",
			header: `<https://api.github.com/user/repos?page=4>; rel=next`,
			want:   4,
			ok:     true,
		},
		{
			name:   "relative URL",
			header: `</user/repos?page=3&per_page=100>; rel="next"`,
			want:   3,
			ok:     true,
		},
		{
			name:   "missing page parameter",
			header: `<https://api.github.com/user/repos?per_page=100>; rel="next"`,
			ok:     false,
		},
		{
			name:   "page zero",
			header: `<https://api.github.com/user/repos?page=0>; rel="next"`,
			ok:     false,
		},
		{
			name:   "malformed",
			header: "garbage",
			ok:     false,
		},
		{
			name:   "empty",
			header: "",
			ok:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := nextPageFromLink(tt.header)
			if ok != tt.ok || got != tt.want {
				t.Fatalf(
					"nextPageFromLink(%q) = (%d, %v), want (%d, %v)",
					tt.header,
					got,
					ok,
					tt.want,
					tt.ok,
				)
			}
		})
	}
}
