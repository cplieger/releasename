// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 cplieger

package upstream

import (
	"strings"
	"testing"
)

// The expected groups follow the upstream pattern itself: its lookahead's
// "." stops at a line end, and its lookbehind takes any number of digits.
func TestGroupPort_reach(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"a resolution further on":           {"Movie-GRP 1080p", ""},
		"a resolution on the next line":     {"Movie-GRP\n1080p", "GRP"},
		"a resolution right after the name": {"Movie-GRP-1080p", ""},
		"an id of many digits":              {"Movie tmdb-" + strings.Repeat("7", 60), ""},
		"many digits and no id":             {"Movie tvdb-" + strings.Repeat("7", 60), strings.Repeat("7", 60)},
	} {
		t.Run(name, func(t *testing.T) {
			got := ""
			for _, m := range releaseGroupMovie.findAll(tc.in) {
				got = tc.in[m[2]:m[3]]
			}
			if got != tc.want {
				t.Errorf("group of %q = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
