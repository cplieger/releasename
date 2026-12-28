package episode

import (
	"strconv"
	"strings"
)

// reading is what one name states, as read classifies it.
type reading struct {
	shapes []shape
	runs   []run
	stated []statement // every S## token, a marker's included, and "Season N", in order
	toks   []token
	// partial is a half ("12.5") or a part of the season ("S02 Part 2").
	partial bool
}

// shape is one marker-shaped token: an S##E## marker or a cross token.
type shape struct {
	season string
	at     int
	cross  bool
}

// seasonStatement returns the first S## token, else the first "Season N".
func (r *reading) seasonStatement() (statement, bool) {
	for _, word := range []bool{false, true} {
		for _, st := range r.stated {
			if st.word == word {
				return st, true
			}
		}
	}
	return statement{}, false
}

// afterSeason reports whether u stands after a season statement.
func (r *reading) afterSeason(u *run) bool {
	return len(r.stated) > 0 && r.stated[0].end <= u.at
}

// seasonOf returns the season u claims under: its marker's, else the latest
// season statement ending before it.
func (r *reading) seasonOf(u *run) (int, bool) {
	digits := u.season
	if digits == "" {
		for _, st := range r.stated {
			if st.end > u.at {
				break
			}
			digits = st.digits
		}
	}
	if digits == "" {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil
}

// statement is a season statement's digits, where it begins and the offset just
// past the digits; word marks a "Season N".
type statement struct {
	digits string
	at     int
	end    int
	word   bool
}

// form is how a run's first number states an episode.
type form uint8

const (
	byMarker form = iota + 1 // an S##E## or ##x## marker's episode
	byE                      // E05
	byWord                   // EP05, Ep 05, Episode 5
	byDash                   // " - 05"
	bySpace                  // " 05 "
	byRange                  // "S2 01-12", "[01 ~ 12]": bare digits opening a range
)

// lettered reports whether f writes a letter before its number, which then
// states an episode whatever follows it.
func (f form) lettered() bool { return f == byMarker || f == byE || f == byWord }

// run is one episode number, or several joined by a range joiner ("E01-E12",
// "01 ~ 12", "S01E01E02"). season holds a marker's season digits; any other
// run takes the latest season statement before it. A range states an episode
// set in every notation, so a name stating one is no season pack.
type run struct {
	season string
	nums   []string
	at     int
	form   form
	extra  bool // a number that counts specials ("OVA - 01")
	alone  bool // a byDash number with no more words behind it ("- 01 [", not "- 100 Years")
}

// readsAlone reports whether u's first number is an episode number by its own
// digits: a spaced number, a range of bare digits or an E## needs two or more, as
// zero-padded notation writes them, so a group's "E1" or a "1-2" is none; a
// marker, EP##, Episode N or a number behind " - " reads any.
func (u *run) readsAlone() bool {
	return u.form == byMarker || u.form == byWord || u.form == byDash || len(u.nums[0]) >= 2
}

// states reports whether u states episodes: one number it reads alone but a
// spaced one ("10 bit"), a range whose first number it reads alone, or a
// lettered run's first number whatever follows it. Bare digits that are no
// range state none ("2014-06-02").
func (u *run) states() bool {
	switch {
	case len(u.nums) == 1:
		return u.form != bySpace && u.readsAlone()
	case u.form.lettered():
		return true
	}
	_, _, isRange := u.span()
	return isRange && u.readsAlone()
}

// span returns a range's first and last episode. Its numbers must not decrease,
// so a date ("2014-06-02") is none, nor does one of years ("[2022-2023]"): see
// maxLooseEpisode.
func (u *run) span() (first, last int, ok bool) {
	if len(u.nums) < 2 {
		return 0, 0, false
	}
	prev := -1
	for _, d := range u.nums {
		n, err := strconv.Atoi(d)
		if err != nil || n < prev {
			return 0, 0, false
		}
		prev = n
	}
	first, _ = strconv.Atoi(u.nums[0])
	return first, prev, prev <= maxLooseEpisode || u.form != byRange && len(u.nums[0]) == len(u.nums[len(u.nums)-1])
}

// episodes returns the episodes a stating run names: its range, else its first
// number.
func (u *run) episodes() (Range, bool) {
	if first, last, ok := u.span(); ok {
		return Range{first, last}, true
	}
	n, err := strconv.Atoi(u.nums[0])
	return Range{n, n}, err == nil
}

// token is one run of ASCII letters and digits. Every other byte, a non-ASCII
// one included, separates tokens; before and after are the separator runs
// around it. inside reports a token within [] or (), where CRCs, resolutions
// and bit depths stand: there eight hex digits are a CRC, bare digits read
// only as a range, and a spaced hyphen joins one ("[01 - 12]"). leads reports
// the first token after an opening bracket.
type token struct {
	text, before, after string
	at                  int
	inside, leads       bool
}

func tokenize(name string) []token {
	var toks []token
	depth, sep := 0, 0
	opened := false
	for i := 0; i < len(name); {
		if !isAlnum(name[i]) {
			switch name[i] {
			case '[', '(':
				depth++
				opened = true
			case ']', ')':
				depth = max(depth-1, 0)
				opened = false
			}
			i++
			continue
		}
		end := i + 1
		for end < len(name) && isAlnum(name[end]) {
			end++
		}
		if n := len(toks); n > 0 {
			toks[n-1].after = name[sep:i]
		}
		toks = append(toks, token{text: name[i:end], before: name[sep:i], at: i, inside: depth > 0, leads: opened && depth > 0})
		sep, i, opened = end, end, false
	}
	if n := len(toks); n > 0 {
		toks[n-1].after = name[sep:]
	}
	return toks
}

// read classifies name's tokens in order. The token after one that added a
// run extends that run when a range joiner separates them and it is a number
// in the run's notation. Only a run is extended, so a codec's or an audio
// tag's digits ("x264-E02", "H.264-E05", "5.1-E02") start no range and the E##
// after them is a number of its own.
func read(name string) reading {
	toks := tokenize(name)
	r := reading{toks: toks}
	open := false // the previous token added or extended a run
	rangeAt := -1 // the token right after a season statement of its own
	for k := 0; k < len(toks); k++ {
		t := toks[k]
		if open && r.extend(t) {
			continue
		}
		runs := len(r.runs)
		lower := strings.ToLower(t.text)
		switch {
		case markerRe.MatchString(t.text):
			if isMarkedHalf(toks, k) {
				k = r.readHalfMark(toks, k)
				continue
			}
			r.readMarkers(t)
		case cross(t.text) != "":
			x := cross(t.text)
			season := t.text[:len(t.text)-len(x)-1]
			r.shapes = append(r.shapes, shape{season: season, at: t.at, cross: true})
			r.runs = append(r.runs, run{nums: []string{x}, season: season, at: t.at + len(season) + 1, form: byMarker})
		case lower[0] == 's' && len(lower) > 1 && digitEnd(lower, 1) == len(lower):
			k, rangeAt = r.readSeason(toks, k)
		case strings.HasPrefix(lower, "season"):
			k, rangeAt = r.readSeasonWord(toks, k)
		case t.inside && crc(t.text):
		default:
			k = r.readNumber(toks, k, lower, k == rangeAt || t.leads)
		}
		open = len(r.runs) > runs
	}
	return r
}

// readSeason records an S## token, with the E## token after it as a marker
// ("S01 E01"). It returns the last token it read and, for a lone S##, the
// token after it, where bare digits may open a range (-1 otherwise).
func (r *reading) readSeason(toks []token, k int) (last, anchor int) {
	t := toks[k]
	if len(t.text) == 5 && t.text[1] == '0' {
		r.readGlued(t)
		return k, -1
	}
	r.stated = append(r.stated, statement{digits: t.text[1:], at: t.at, end: t.at + len(t.text)})
	if k+1 == len(toks) || !joinsMarker(toks[k+1].before) {
		return k, k + 1
	}
	nums := eNumbers(toks[k+1].text)
	if nums == nil {
		return k, k + 1
	}
	r.shapes = append(r.shapes, shape{season: t.text[1:], at: t.at})
	if isMarkedHalf(toks, k+1) {
		r.partial = true
		return k + 2, -1
	}
	r.addRuns(nums, run{season: t.text[1:], at: toks[k+1].at, form: byMarker})
	return k + 1, -1
}

// readGlued records a mark without its E: S0107 is S01E07.
func (r *reading) readGlued(t token) {
	season, number := t.text[1:3], t.text[3:]
	r.shapes = append(r.shapes, shape{season: season, at: t.at})
	r.stated = append(r.stated, statement{digits: season, at: t.at, end: t.at + 3})
	r.runs = append(r.runs, run{nums: []string{number}, season: season, at: t.at + 3, form: byMarker})
}

// readSeasonWord records a "Season N" as readSeason does an S##, or an "Nth
// Season", behind which a number is an episode.
func (r *reading) readSeasonWord(toks []token, k int) (last, anchor int) {
	if k > 0 && len(toks[k].text) == len("season") {
		if digits, ok := ordinal(toks[k-1].text); ok {
			if digits != "" {
				r.stated = append(r.stated, statement{digits: digits, at: toks[k-1].at, end: toks[k].at + len(toks[k].text), word: true})
			}
			return k, k + 1
		}
	}
	digits, at, used := wordNumber(toks, k, len("season"))
	if digits == "" {
		return k, -1
	}
	r.stated = append(r.stated, statement{digits: digits, at: toks[k].at, end: at + len(digits), word: true})
	return k + used, k + used + 1
}

// readHalfMark records the season of "S01E21.5", which names no episode.
func (r *reading) readHalfMark(toks []token, k int) (last int) {
	t := toks[k]
	m := markerRe.FindStringSubmatchIndex(t.text)
	r.shapes = append(r.shapes, shape{season: t.text[m[2]:m[3]], at: t.at + m[0]})
	r.stated = append(r.stated, statement{digits: t.text[m[2]:m[3]], at: t.at + m[0], end: t.at + m[3]})
	r.partial = true
	return k + 1
}

// readMarkers records every S##E## marker in t with a run at its episode, the
// last one with the E## runs glued after it ("S01E01E02").
func (r *reading) readMarkers(t token) {
	ms := markerRe.FindAllStringSubmatchIndex(t.text, -1)
	for _, m := range ms {
		r.shapes = append(r.shapes, shape{season: t.text[m[2]:m[3]], at: t.at + m[0]})
		r.stated = append(r.stated, statement{digits: t.text[m[2]:m[3]], at: t.at + m[0], end: t.at + m[3]})
	}
	last := ms[len(ms)-1]
	for _, m := range ms[:len(ms)-1] {
		r.runs = append(r.runs, run{nums: []string{t.text[m[4]:m[5]]}, season: t.text[m[2]:m[3]], at: t.at + m[4], form: byMarker})
	}
	nums := append([]string{t.text[last[4]:last[5]]}, eNumbers(t.text[last[1]:])...)
	r.addRuns(nums, run{season: t.text[last[2]:last[3]], at: t.at + last[4], form: byMarker})
}

// addRuns adds u for each group of numbers that follow each other: "E01E02E03" is
// one range, "E01E03" names two episodes.
func (r *reading) addRuns(nums []string, u run) {
	start := 0
	for i := 1; i <= len(nums); i++ {
		if i < len(nums) && follows(nums[i-1], nums[i]) {
			continue
		}
		u.nums = nums[start:i:i]
		r.runs = append(r.runs, u)
		start = i
	}
}

// follows reports whether next is the number after n.
func follows(n, next string) bool {
	a, err := strconv.Atoi(n)
	b, nextErr := strconv.Atoi(next)
	return err == nil && nextErr == nil && b == a+1
}

// readNumber reads an episode number, an E## token, an EP## or Episode N, or
// bare digits as readDigits does, and returns the last token it read.
func (r *reading) readNumber(toks []token, k int, lower string, anchored bool) int {
	t := toks[k]
	if last, ok := r.readE(toks, k); ok {
		return last
	}
	if word := cutNumber(t.text); len(word) < len(t.text) && extraWord(toks, k) == ExtraSpecial {
		if digits, ok := number(t.text[len(word):]); ok {
			r.runs = append(r.runs, run{nums: []string{digits}, at: t.at + len(word), form: byWord, extra: true})
		}
		return k
	}
	for _, word := range []string{"episodes", "episode", "eps", "ep"} {
		if strings.HasPrefix(lower, word) {
			if digits, at, used := wordNumber(toks, k, len(word)); digits != "" {
				if isHalf(toks, k+used) {
					r.partial = true
					return k + used + 1
				}
				r.runs = append(r.runs, run{nums: []string{digits}, at: at, form: byWord})
				return k + used
			}
			return k
		}
	}
	return r.readDigits(toks, k, anchored)
}

// readE reads token k as E## numbers and returns the last token it read. The one
// behind an opening or ending counts those.
func (r *reading) readE(toks []token, k int) (last int, ok bool) {
	nums := eNumbers(toks[k].text)
	if nums == nil {
		return k, false
	}
	behind := Extra(0)
	if k > 0 {
		behind = extraWord(toks, k-1)
	}
	switch {
	case behind == ExtraTheme:
	case isHalf(toks, k):
		r.partial = true
		return k + 1, true
	default:
		r.addRuns(nums, run{at: toks[k].at, form: byE, extra: behind == ExtraSpecial})
	}
	return k, true
}

// readDigits reads bare digits: outside brackets a number after " - " or
// spaced as standsSpaced says, and, where anchored (right after a season statement or
// opening a bracket), digits a range joiner parts from the next number.
// Unanchored, such digits are a volume's, a part's or a title's ("Vol.1-6")
// and it skips them whole. It returns the last token it read.
func (r *reading) readDigits(toks []token, k int, anchored bool) int {
	t := toks[k]
	digits, ok := bareNumber(toks, k)
	if !ok {
		return k
	}
	switch {
	case !t.inside && (isDashed(t) || len(digits) > 1) && isHalf(toks, k):
		r.partial = true
		return k + 1
	case !t.inside && isDashed(t):
		return r.readDashed(toks, k, digits)
	case joinsNumber(toks, k):
		if anchored {
			r.runs = append(r.runs, run{nums: []string{digits}, at: t.at, form: byRange})
			return k
		}
		for joinsNumber(toks, k) {
			k++
		}
	case !t.inside && standsSpaced(toks, k):
		r.runs = append(r.runs, run{nums: []string{digits}, at: t.at, form: bySpace, extra: k > 0 && extraWord(toks, k-1) == ExtraSpecial})
	}
	return k
}

// bareNumber reads token k as digits short enough for an episode; the number of an
// opening or ending counts those.
func bareNumber(toks []token, k int) (digits string, ok bool) {
	digits, ok = number(toks[k].text)
	ok = ok && len(digits) <= maxDigits && (!isDashed(toks[k]) || !isYear(digits))
	return digits, ok && (k == 0 || extraWord(toks, k-1) != ExtraTheme)
}

func isDashed(t token) bool { return strings.HasSuffix(t.before, " - ") }

// readDashed records the number digits behind a " - ", with the last one of a range
// written the same way, and returns the last token it read.
func (r *reading) readDashed(toks []token, k int, digits string) int {
	u := run{nums: []string{digits}, at: toks[k].at, form: byDash, alone: standsAlone(toks, k), extra: k > 0 && extraWord(toks, k-1) == ExtraSpecial}
	last, isRange := dashedLast(toks, k)
	if isRange {
		u.nums = append(u.nums, last)
		k++
	}
	r.runs = append(r.runs, u)
	return k
}

// isHalf reports whether the number of token k goes on as a half ("12.5", "05.75").
func isHalf(toks []token, k int) bool {
	if k+1 >= len(toks) || toks[k].after != "." {
		return false
	}
	digits, ok := number(toks[k+1].text)
	return ok && len(digits) <= 2
}

// dashedLast is the number that a " - " parts from the one of token k and that
// ends the name or stands before a bracket ("Show - 109 - 110 [BD]"). Before more
// words it begins an episode's title ("Monster - 11 - 511 Kinderheim").
func dashedLast(toks []token, k int) (digits string, ok bool) {
	if k+1 == len(toks) || toks[k+1].before != " - " {
		return "", false
	}
	after := strings.TrimSpace(toks[k+1].after)
	if len(toks) > k+2 && (after == "" || !strings.ContainsAny(after[:1], "[(")) {
		return "", false
	}
	return number(toks[k+1].text)
}

// standsSpaced reports whether token k is a number between spaces and no tag's.
func standsSpaced(toks []token, k int) bool {
	return strings.HasSuffix(toks[k].before, " ") && spacedEnd(toks, k) && !isTag(toks, k)
}

// spacedEnd reports whether a spaced number ends at token k: a space follows
// it, the name ends there, or only a dotted file suffix does (".mkv",
// ".en.srt"). A suffix token starts with a letter, so a dotted year or
// resolution (".2010", ".1080p") is none.
func spacedEnd(toks []token, k int) bool {
	t := toks[k]
	if strings.HasPrefix(t.after, " ") || k+1 == len(toks) && t.after == "" {
		return true
	}
	tail := toks[k+1:]
	if t.after != "." || len(tail) == 0 || len(tail) > maxSuffixes || tail[len(tail)-1].after != "" {
		return false
	}
	for i, s := range tail {
		if i > 0 && s.before != "." || len(s.text) > maxSuffixLen || !isLetter(s.text[0]) {
			return false
		}
	}
	return true
}

// isTag reports whether the spaced number of token k is a bit depth ("10 bits"), a
// codec ("H 264") or a year.
func isTag(toks []token, k int) bool {
	n := toks[k].text
	switch {
	case k+1 < len(toks) && (strings.EqualFold(toks[k+1].text, "bit") || strings.EqualFold(toks[k+1].text, "bits")):
		return true
	case k > 0 && (strings.EqualFold(toks[k-1].text, "h") || strings.EqualFold(toks[k-1].text, "x")):
		return n == "264" || n == "265" || n == "266"
	}
	return isYear(n)
}

func isYear(digits string) bool {
	return len(digits) == 4 && (digits[:2] == "19" || digits[:2] == "20")
}

// isMarkedHalf is isHalf behind a mark, where only ".5" is one and no channel count
// ("S01E05.5.1").
func isMarkedHalf(toks []token, k int) bool {
	if k+1 >= len(toks) || toks[k].after != "." || toks[k+1].text != "5" {
		return false
	}
	return toks[k+1].after != "." || k+2 == len(toks) || len(toks[k+2].text) > 1
}

// standsAlone reports whether no more words follow the number of token k: the end, a
// bracket, another " - " or the sign of a range does. A version or an END is no word.
func standsAlone(toks []token, k int) bool {
	for k+1 < len(toks) && toks[k].after == " " && (version(toks[k+1].text) || toks[k+1].text == "END") {
		k++
	}
	after := strings.TrimSpace(toks[k].after)
	return k+1 == len(toks) || after != "" && strings.ContainsAny(after[:1], "[(-~+&")
}

// extend joins t to the last run when a range joiner precedes it and t is a
// number in the run's notation: digits, an E## after an E## or a marker, an
// EP## after an EP##.
func (r *reading) extend(t token) bool {
	u := &r.runs[len(r.runs)-1]
	var nums []string
	e := false
	if digits, ok := number(t.text); ok {
		nums = []string{digits}
	} else if u.form == byMarker || u.form == byE {
		nums, e = eNumbers(t.text), true
	} else if u.form == byWord && strings.HasPrefix(strings.ToLower(t.text), "ep") {
		if digits, ok := number(t.text[2:]); ok {
			nums = []string{digits}
		}
	}
	if len(nums) == 0 || !joinsRange(t.before, e, t.inside) && !joinsNext(t.before, u.nums[len(u.nums)-1], nums[0]) {
		return false
	}
	u.nums = append(u.nums, nums...)
	return true
}

// wordNumber reads the number a spelled-out word ending at prefix states,
// glued to it ("EP05") or after one or two of " ._" or a "-" ("Ep. 05",
// "Season 2"), and how many tokens past k it read. A " - " joins none, since
// it opens the dash form ("2nd Season - 05").
func wordNumber(toks []token, k, prefix int) (digits string, at, used int) {
	t := toks[k]
	if rest := t.text[prefix:]; rest != "" {
		if digits, ok := number(rest); ok {
			return digits, t.at + prefix, 0
		}
		return "", 0, 0
	}
	if k+1 < len(toks) {
		sep := toks[k+1].before
		if sep == "-" || len(sep) <= 2 && strings.Trim(sep, " ._") == "" {
			if digits, ok := number(toks[k+1].text); ok {
				return digits, toks[k+1].at, 1
			}
		}
	}
	return "", 0, 0
}

// joinsMarker reports whether sep may part an S## from its E## ("S01 E01",
// "S01.E05"); a wider gap ("S01 - - - E05") reaches across unrelated text.
func joinsMarker(sep string) bool {
	return len(sep) <= 3 && strings.Trim(sep, " ._-") == ""
}

// joinsRange reports whether sep joins two numbers into a range: a hyphen, a
// tilde with optional spaces, a dot before an E## ("E01.E02") or, inside
// brackets, a spaced hyphen. Outside them a " - " parts a title's number from
// an episode's ("Show 100 - 05").
func joinsRange(sep string, beforeE, inside bool) bool {
	j := strings.Trim(sep, " ")
	return sep == "-" || j == "~" || inside && j == "-" || beforeE && sep == "."
}

// joinsNext reports whether sep is a "+" or "&" between a number and the next one
// ("10+11"): two episodes in one file.
func joinsNext(sep, number, next string) bool {
	if j := strings.Trim(sep, " "); j != "+" && j != "&" {
		return false
	}
	return follows(number, next)
}

// joinsNumber reports whether a range joiner parts token k from a number.
func joinsNumber(toks []token, k int) bool {
	if k+1 == len(toks) {
		return false
	}
	_, ok := number(toks[k+1].text)
	return ok && joinsRange(toks[k+1].before, false, toks[k+1].inside)
}

// crc reports whether s is eight hex digits, a CRC-32 as release names write
// one in brackets ("E5A2C3D1", "E0123456").
func crc(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := range len(s) {
		if !isDigit(s[i]) && (s[i]|0x20 < 'a' || s[i]|0x20 > 'f') {
			return false
		}
	}
	return true
}

// cross returns the episode digits of a whole ##x## token, or "". The episode
// half needs two or three digits, as real notation pads ("01x08") while an
// aspect ratio does not ("4x3", "16x9"); a resolution ("1920x1080") is too wide
// for either half, and "0x539" is a hexadecimal number.
func cross(s string) string {
	x := digitEnd(s, 0)
	if x == 0 || x > 2 || x == len(s) || s[x]|0x20 != 'x' {
		return ""
	}
	end := digitEnd(s, x+1)
	if end != len(s) || end-x-1 < 2 || end-x-1 > 3 || s[0] == '0' && x == 1 && end-x-1 == 3 {
		return ""
	}
	return s[x+1:]
}

// eNumbers reads a token of E## runs ("E05", "E01E02") with an optional
// version suffix ("E05v2"), or returns nil.
func eNumbers(s string) []string {
	var nums []string
	i := 0
	for i < len(s) && s[i]|0x20 == 'e' {
		end := digitEnd(s, i+1)
		if end == i+1 || end > i+1+maxLettered {
			return nil
		}
		nums = append(nums, s[i+1:end])
		i = end
	}
	if i < len(s) && !version(s[i:]) {
		return nil
	}
	return nums
}

// number reads a token of digits with an optional version suffix ("05v2").
func number(s string) (digits string, ok bool) {
	end := digitEnd(s, 0)
	if end == 0 || end < len(s) && !version(s[end:]) {
		return "", false
	}
	return s[:end], true
}

func version(s string) bool {
	return len(s) > 1 && s[0]|0x20 == 'v' && digitEnd(s, 1) == len(s)
}

func digitEnd(s string, i int) int {
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}

func isAlnum(b byte) bool {
	return isDigit(b) || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isLetter(b byte) bool { return isAlnum(b) && !isDigit(b) }
