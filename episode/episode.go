// Package episode reads which season and episodes a release, file or subtitle name
// states. It reads the name once into runs of ASCII letters and digits; every
// notation is case-insensitive, and an underscore counts as a space:
//
//   - S##E##, S## E## and ##x##, with a range such as S01E01-E12;
//   - S##, Season N, and an episode after them (S2 - 05, S2 01-12);
//   - with no season, " - 05", E05, EP05, Episode 5 and a spaced 05.
//
// It never guesses from a year, a resolution, a bit depth, a checksum or an aspect
// ratio, and it decides nothing: each program draws its own conclusion.
package episode

import (
	"regexp"
	"strconv"
	"strings"
)

// Reading is what a name states. The zero Reading but for Start is a name that
// states nothing.
type Reading struct {
	// Episodes is each mark that names a season and its episodes, in the order of
	// the name.
	Episodes []Span
	// Absolute is the episode or range the name states with no season, when
	// HasAbsolute. A name with one of Episodes has none.
	Absolute Range
	// Leading is a bare number at the very start ("6 - A Golden Crown"), when
	// HasLeading. It is an episode only where the season is known from elsewhere.
	Leading int
	// Season is the season the name states, when HasSeason.
	Season int
	// Start is the byte where the first season or episode begins, so the title
	// stands before it; -1 when the name states none.
	Start       int
	HasAbsolute bool
	// Bare is an Absolute that is neither behind a dash nor behind a word
	// ("Gintama 127"), so it can also belong to the title ("Mob Psycho 100").
	Bare       bool
	HasLeading bool
	HasSeason  bool
	// Pack is a season with no episode, no number and no Extra beside it.
	Pack bool
	// Extra is what the name says it is in place of an episode. A special with its
	// season has no number here; one with none keeps it as Absolute.
	Extra Extra
	// Complete is a word for a release that holds everything (Complete, Batch).
	Complete bool
}

// Span is the episodes First to Last of a season, both included. Its length has no
// limit: "S01E0001-E9999" is one of 9,999, so bound what you count through.
type Span struct{ Season, First, Last int }

// Range is the episodes First to Last, both included, and has no limit either.
type Range struct{ First, Last int }

// Extra is a kind of video beside the episodes.
type Extra uint8

// The extras; the zero value is none. A "+ OVA" behind a season is none: the
// release holds both.
const (
	ExtraSpecial Extra = iota + 1 // SP, OVA, OAD, Special, Extras
	ExtraTheme                    // an opening or ending: NCOP, ED 2, Clean Opening
	ExtraClip                     // PV, CM, Menu, Trailer, Preview, Music Video
)

// String is the extra's word for a log: "special", "theme", "clip", or "none".
func (e Extra) String() string {
	switch e {
	case ExtraSpecial:
		return "special"
	case ExtraTheme:
		return "theme"
	case ExtraClip:
		return "clip"
	}
	return "none"
}

var (
	// markerRe reads S##E## inside one token, so a marker glued to its title
	// ("TheOfficeS01E05") still reads: the digits after both letters delimit it,
	// and an audio tag ("DTS5.1") or a word ("Edition") lacks one of them.
	markerRe   = regexp.MustCompile(`(?i)s(\d+)e(\d{1,5})`)
	completeRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:batch|complete)(?:[^a-z0-9]|$)`)
)

// A file suffix after a spaced number is at most three dotted tokens of up to
// six bytes, as in ".eng.forced.srt": a longer dotted tail is a title's words.
const (
	maxSuffixes  = 3
	maxSuffixLen = 6
)

// maxLooseEpisode ends a range of bare digits and one whose numbers have different
// lengths, so a year is none: "S01E01-1923" would span 1 to 1923.
const maxLooseEpisode = 999

// maxDigits is the longest bare number that can be an episode.
const maxDigits = 4

// maxLettered is the longest number behind an E: one of six digits is a date.
const maxLettered = 5

// Read reads what name states. A range counts only when it does not run
// backwards, and past episode 999 only behind a letter, a word or a dash and when
// both its numbers have as many digits ("E1000-E1010"); of any other the first number counts alone. A half ("12.5") is
// no number.
func Read(name string) Reading {
	name = strings.ReplaceAll(name, "_", " ")
	r := read(name)
	out := Reading{Start: -1, Extra: r.extra()}
	out.Season, out.HasSeason = r.season()
	out.Episodes = r.spans()
	at := -1
	if len(r.shapes) == 0 && len(out.Episodes) == 0 {
		out.Absolute, out.Bare, at = r.absolute()
		out.HasAbsolute = at >= 0
	}
	out.Pack = out.HasSeason && len(out.Episodes) == 0 && !out.HasAbsolute && !r.half && out.Extra == 0 && !r.statesEpisode()
	if len(out.Episodes) == 0 {
		out.Leading, out.HasLeading = leading(name)
	}
	// In the name of one episode the word belongs to its title.
	one := len(out.Episodes) == 1 && out.Episodes[0].First == out.Episodes[0].Last ||
		out.HasAbsolute && out.Absolute.First == out.Absolute.Last
	out.Complete = !one && completeRe.MatchString(name)
	out.Start = r.start(at)
	return out
}

// spans are the marks and, under a season stated before them, the episodes in
// another notation.
func (r *reading) spans() []Span {
	var out []Span
	for i := range r.runs {
		u := &r.runs[i]
		// Beside a marker, which numbers the name, a lone number is a tag or a
		// group's ("x264-E02") and bare digits a title's ("Part.1-2"), so only
		// a lettered run of numbers adds episodes.
		if u.extra || u.form != byMarker && len(r.shapes) > 0 && (len(u.nums) == 1 || !u.form.lettered()) || !u.states() {
			continue
		}
		season, seasoned := r.seasonOf(u)
		if e, ok := u.episodes(); ok && seasoned {
			out = append(out, Span{Season: season, First: e.First, Last: e.Last})
		}
	}
	return out
}

// season is that of the first S## token, a marker's included, else of "Season N",
// else of the cross form. The first form present decides, whether or not its
// digits fit an int: falling through would answer with another notation's season.
func (r *reading) season() (season int, ok bool) {
	if st, found := r.seasonStatement(); found {
		n, err := strconv.Atoi(st.digits)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	for _, s := range r.shapes {
		if s.cross {
			n, _ := strconv.Atoi(s.season) // at most two digits
			return n, true
		}
	}
	return 0, false
}

// statesEpisode reports a marker, an episode with its letter or word, or bare
// digits after a season.
func (r *reading) statesEpisode() bool {
	if len(r.shapes) > 0 {
		return true
	}
	for i := range r.runs {
		u := &r.runs[i]
		if u.states() && (u.form.lettered() || r.afterSeason(u)) {
			return true
		}
	}
	return false
}

// absolute is the episode of a name with no season beside it, and where it stands,
// or -1: the one of the lowest rank.
func (r *reading) absolute() (e Range, bare bool, at int) {
	var best [spacedNumber + 1]*run
	for i := range r.runs {
		u := &r.runs[i]
		// Of spaced numbers the last counts, since a title's comes first
		// ("Mob Psycho 100 05.mkv"), of the others the first.
		if k, ok := r.rank(u); ok && (best[k] == nil || k == spacedNumber) {
			best[k] = u
		}
	}
	for k, u := range best {
		if u == nil {
			continue
		}
		if e, ok := u.episodes(); ok {
			return e, k == spacedNumber, u.at
		}
	}
	return Range{}, false, -1
}

// The ranks of a number with no season: behind a dash with no more words after it
// ("- 01 ["), behind a dash ("- 100 Years Quest"), behind a letter or word, spaced.
const (
	dashedAlone = iota
	dashed
	wordNumbered
	spacedNumber
)

func (r *reading) rank(u *run) (rank int, ok bool) {
	if _, _, isRange := u.span(); !u.readsAlone() || u.extra && len(r.stated) > 0 || len(u.nums) > 1 && !isRange && !u.form.lettered() {
		return 0, false
	}
	switch u.form {
	case byDash:
		if u.alone {
			return dashedAlone, true
		}
		return dashed, true
	case byE, byWord:
		return wordNumbered, true
	case bySpace:
		// Before the season it is the title's ("Show 99 - S01").
		return spacedNumber, len(r.stated) == 0 || r.afterSeason(u)
	case byMarker, byRange:
		// a marker has its season, and a bare range in a bracket counts files
	}
	return 0, false
}

// leading is the number a name begins with: one to three digits and one of
// " ._-", so a resolution ("1080p") or a year ("2011 - ") is none.
func leading(name string) (int, bool) {
	end := digitEnd(name, 0)
	if end == 0 || end > 3 || end == len(name) || !strings.ContainsRune(" ._-", rune(name[end])) || halfAt(name, end) {
		return 0, false
	}
	n, _ := strconv.Atoi(name[:end]) // at most three digits
	return n, true
}

// halfAt reports whether the number that ends at end goes on as a half ("12.5").
func halfAt(name string, end int) bool {
	return end+1 < len(name) && name[end] == '.' && isDigit(name[end+1]) && (end+2 == len(name) || !isAlnum(name[end+2]))
}

// start is the first of a mark, a season and the absolute number at.
func (r *reading) start(at int) int {
	for _, s := range r.shapes {
		at = earlier(at, s.at)
	}
	for _, s := range r.stated {
		at = earlier(at, s.at)
	}
	return at
}

func earlier(a, b int) int {
	if a < 0 || b < a {
		return b
	}
	return a
}
