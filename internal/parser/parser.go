// Package parser extracts media metadata from release names such as
// "Movie.2021.1080p.BluRay.x264-GROUP", "Show S01E05 720p WEB-DL" and
// scene-style anime names like "[SubsPlease] Title - 08 (1080p) [HEVC]".
package parser

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/fragoler/linkrr/internal/domain"
)

// Token tables map lower-case release tokens to their canonical display
// values. Only the canonical value is ever written into Jellyfin names.
var qualityTokens = map[string]string{
	"2160p": "2160p", "1080p": "1080p", "1080i": "1080i",
	"720p": "720p", "576p": "576p", "480p": "480p",
	"4k": "2160p", "uhd": "2160p",
}

var sourceTokens = map[string]string{
	"bluray": "BluRay", "blu-ray": "BluRay", "bdrip": "BluRay",
	"bdremux": "BluRay", "remux": "BluRay",
	"web-dl": "WEB-DL", "webdl": "WEB-DL", "webrip": "WEBRip",
	"hdtv": "HDTV", "dvdrip": "DVD", "dvdr": "DVD", "dvd": "DVD",
}

var codecTokens = map[string]string{
	"x264": "x264", "h264": "x264", "h.264": "x264", "avc": "x264",
	"x265": "x265", "h265": "x265", "h.265": "x265", "hevc": "x265",
	"xvid": "XviD", "divx": "XviD",
}

var editionTokens = map[string]string{
	"extended": "Extended", "remastered": "Remastered", "uncut": "Uncut",
	"unrated": "Unrated", "directorscut": "Director's Cut",
	"imax": "IMAX", "theatrical": "Theatrical", "proper": "Proper",
	"repack": "Repack",
}

// audioChannelRe matches multi-channel audio annotations like "DDP5.1" or
// "AC3 7.1" that would otherwise be mistaken for episode numbers.
var audioChannelRe = regexp.MustCompile(`(?i)[257]\.[01]\b`)

func tokensRe(tokens map[string]string) *regexp.Regexp {
	keys := make([]string, 0, len(tokens))
	for k := range tokens {
		keys = append(keys, regexp.QuoteMeta(k))
	}
	// Longest first so "web-dl" wins over "web" and "h.264" over "h.2".
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	return regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(` + strings.Join(keys, "|") + `)(?:[^a-z0-9]|$)`)
}

var (
	qualityTokenRe = tokensRe(qualityTokens)
	sourceTokenRe  = tokensRe(sourceTokens)
	codecTokenRe   = tokensRe(codecTokens)
	editionTokenRe = tokensRe(editionTokens)

	yearRe   = regexp.MustCompile(`(?:19|20)\d{2}`)
	sxeRe    = regexp.MustCompile(`(?i)\bs(\d{1,2})[\s._-]*e(\d{1,3})(?:e(\d{1,3}))?\b`)
	endEpRe  = regexp.MustCompile(`(?i)^[\s._-]*-?[\s._-]*(?:e)?(\d{1,3})\b`)
	altSxeRe = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,3})\b`)
	// seasonRe matches season packs such as "Show S03 1080p" or
	// "Show Season 3" without an episode marker. A follow-up check in
	// code rejects matches that are actually the season part of an
	// "S03-E04" pattern (RE2 has no lookahead).
	seasonRe      = regexp.MustCompile(`(?i)\b(?:s|season[\s._-]?)(\d{1,2})\b`)
	episodeTailRe = regexp.MustCompile(`(?i)^[\s._-]*e\d`)
	// looseEpRe matches bare episode numbers ("Show - 05", "EP05",
	// "[05]") in names without a year; the "e"/"episode" prefix itself
	// is optional.
	looseEpRe = regexp.MustCompile(`(?i)(?:^|[\s._\-\[])(?:e(?:pisode|p)?[\s._]?)?0*(\d{1,3})(?:v\d{1,2})?(?:$|[\s._\-\]])`)
	// tightEpRe is used when a year is present: only distinctly
	// anime-style " - NNN" / "[NNN]" separators are accepted, so strings
	// like "Argo.2012.720p.DD5.1" stay movies.
	tightEpRe = regexp.MustCompile(`(?i)(?:\s-\s|\[)0*(\d{1,3})(?:v\d{1,2})?(?:$|[\s._\-\]])`)

	bracketGroupRe  = regexp.MustCompile(`^\[([^\[\]]+)\]\s*`)
	trailingGroupRe = regexp.MustCompile(`-([A-Za-z0-9@._]{2,24})$`)
	// groupEpisodeRe rejects trailing dash groups that are really episode
	// tails ("Show.S01E01-E02").
	groupEpisodeRe = regexp.MustCompile(`(?i)^e\d`)
)

// isToken reports whether s is one of the known quality/source/codec/
// edition tokens; used to reject bracket contents like "[1080p]" as a
// release group.
func isToken(s string) bool {
	l := strings.ToLower(s)
	for _, table := range []map[string]string{qualityTokens, sourceTokens, codecTokens, editionTokens} {
		if _, ok := table[l]; ok {
			return true
		}
	}
	return false
}

// findToken returns the canonical value of the first token matched by re
// in s, together with the start index of its boundary (-1 when absent).
// The boundary start (m[0]) — not the token start — is returned so the
// title cut also drops the separator in front of the token.
func findToken(re *regexp.Regexp, table map[string]string, s string) (string, int) {
	m := re.FindStringSubmatchIndex(s)
	if m == nil {
		return "", -1
	}
	return table[strings.ToLower(s[m[2]:m[3]])], m[0]
}

// Parser turns release names into domain.Meta values and episode
// coordinates. Implementations must be pure: no I/O, no state.
type Parser interface {
	// Parse reads metadata out of a release (folder or file) name.
	Parse(name string) domain.Meta
	// ParseFile reads season/episode coordinates out of a video file
	// name, falling back to the given season/episode when nothing
	// matches. The returned ref has File set to the input name.
	ParseFile(name string, fallbackSeason, fallbackEpisode int) domain.EpisodeRef
}

type releaseParser struct{}

// New returns the default release-name parser.
func New() Parser { return &releaseParser{} }

// Parse implements Parser. Episode numbers are intentionally not part of
// the result: they are recovered per video file by ParseFile.
func (releaseParser) Parse(name string) domain.Meta {
	working := strings.TrimSpace(name)
	meta := domain.Meta{}
	cuts := []int{} // start indexes of everything that is not the title

	// Leading scene group in brackets: "[SubsPlease] Title - 08".
	if m := bracketGroupRe.FindStringSubmatchIndex(working); m != nil {
		content := working[m[2]:m[3]]
		if !isToken(content) {
			meta.Group = content
			working = working[m[1]:]
		}
	}
	// Trailing dashed group: "...-GRP". Guards avoid eating real content:
	// known tokens, episode tails ("...-E02"), years and overly long
	// candidates are all rejected; a dash that belongs to a multi-part
	// token ("WEB-DL") is detected via the token preceding it.
	if m := trailingGroupRe.FindStringSubmatchIndex(working); m != nil {
		content := working[m[2]:m[3]]
		combined := lastTokenRun(working[:m[2]]) + "-" + strings.ToLower(content)
		if len(content) <= 24 &&
			!groupEpisodeRe.MatchString(content) &&
			!yearRe.MatchString(content) &&
			!tokensInString(content) &&
			!isToken(combined) {
			meta.Group = content
			working = strings.TrimRight(working[:m[2]], "- ._")
		}
	}
	// Audio channel annotations ("5.1", "7.0") confuse episode detection;
	// strip them before any episode scanning.
	working = audioChannelRe.ReplaceAllString(working, " ")

	// Year first: it feeds the title cut and picks the episode heuristic.
	yearStart, yearEnd := -1, -1
	if m := yearRe.FindStringSubmatchIndex(working); m != nil {
		meta.Year = atoi(working[m[0]:m[1]])
		yearStart, yearEnd = m[0], m[1]
		cuts = append(cuts, m[0])
	}

	// Season/episode markers decide the kind. markerEnd remembers where
	// the marker ends for releases that start with it ("1x05 - Title").
	markerEnd := 0
	if m := sxeRe.FindStringSubmatchIndex(working); m != nil {
		meta.Kind = domain.KindSeries
		meta.Season = atoi(working[m[2]:m[3]])
		markerEnd = m[1]
		cuts = append(cuts, m[0])
	} else if m := altSxeRe.FindStringSubmatchIndex(working); m != nil {
		meta.Kind = domain.KindSeries
		meta.Season = atoi(working[m[2]:m[3]])
		markerEnd = m[1]
		cuts = append(cuts, m[0])
	} else if m := seasonRe.FindStringSubmatchIndex(working); m != nil && !episodeTailRe.MatchString(working[m[1]:]) {
		// Season pack: episodes are recovered per file later.
		meta.Kind = domain.KindSeries
		meta.Season = atoi(working[m[2]:m[3]])
		markerEnd = m[1]
		cuts = append(cuts, m[0])
	} else {
		// Bare-episode heuristics, scoped to the part after the year when
		// one exists so audio or codec digits never win.
		region, offset, re := working, 0, looseEpRe
		if yearStart >= 0 {
			region, offset, re = working[yearEnd:], yearEnd, tightEpRe
		}
		if m := re.FindStringSubmatchIndex(region); m != nil && validEp(atoi(region[m[2]:m[3]])) {
			meta.Kind = domain.KindSeries
			markerEnd = offset + m[1]
			cuts = append(cuts, offset+m[0])
		}
	}

	// Quality/source/codec/edition tokens.
	q, qStart := findToken(qualityTokenRe, qualityTokens, working)
	if qStart >= 0 {
		meta.Quality, cuts = q, append(cuts, qStart)
	}
	src, sStart := findToken(sourceTokenRe, sourceTokens, working)
	if sStart >= 0 {
		meta.Source, cuts = src, append(cuts, sStart)
	}
	codec, cStart := findToken(codecTokenRe, codecTokens, working)
	if cStart >= 0 {
		meta.Codec, cuts = codec, append(cuts, cStart)
	}
	edition, eStart := findToken(editionTokenRe, editionTokens, working)
	if eStart >= 0 {
		meta.Edition, cuts = edition, append(cuts, eStart)
	}

	// The title is everything before the earliest tag/marker; releases
	// that start with the marker ("1x05 - Title") put the title after it.
	title := working
	minCut := -1
	for _, c := range cuts {
		if c >= 0 && (minCut < 0 || c < minCut) {
			minCut = c
		}
	}
	if minCut > 0 {
		title = working[:minCut]
	} else if minCut == 0 && markerEnd > 0 {
		title = working[markerEnd:]
	}
	meta.Title = cleanTitle(title)

	if meta.Kind == "" {
		meta.Kind = domain.KindMovie
	}
	if meta.Kind == domain.KindSeries {
		if meta.Season <= 0 {
			meta.Season = 1
		}
	} else {
		meta.Season = 0
	}
	return meta
}

// tokensInString reports whether any known release token appears in s.
func tokensInString(s string) bool {
	return qualityTokenRe.MatchString(s) || sourceTokenRe.MatchString(s) ||
		codecTokenRe.MatchString(s) || editionTokenRe.MatchString(s)
}

// lastTokenRun returns the trailing alphanumeric run of s, lower-cased;
// used to recognize dashes that belong to tokens like "WEB-DL".
func lastTokenRun(s string) string {
	trimmed := strings.TrimRight(s, " ._")
	i := len(trimmed)
	for i > 0 {
		r := trimmed[i-1]
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.') {
			break
		}
		i--
	}
	return strings.ToLower(trimmed[i:])
}

// ParseFile implements Parser.
func (p releaseParser) ParseFile(name string, fallbackSeason, fallbackEpisode int) domain.EpisodeRef {
	base := stripExtension(name)
	ref := domain.EpisodeRef{File: name}

	if loc := sxeRe.FindStringSubmatchIndex(base); loc != nil {
		ref.Season = atoi(base[loc[2]:loc[3]])
		ref.Episode = atoi(base[loc[4]:loc[5]])
		if loc[6] >= 0 {
			// "S02E10E11" style: the regex captured the second episode.
			if v := atoi(base[loc[6]:loc[7]]); v > ref.Episode {
				ref.EndEpisode = v
			}
		}
		if e := endEpRe.FindStringSubmatch(base[loc[1]:]); e != nil {
			if v := atoi(e[1]); v > ref.Episode {
				ref.EndEpisode = v
			}
		}
	} else if m := altSxeRe.FindStringSubmatch(base); m != nil {
		ref.Season, ref.Episode = atoi(m[1]), atoi(m[2])
	} else {
		cleaned := audioChannelRe.ReplaceAllString(base, " ")
		if m := looseEpRe.FindStringSubmatch(cleaned); m != nil && validEp(atoi(m[1])) {
			ref.Episode = atoi(m[1])
		}
	}
	if ref.Season <= 0 {
		ref.Season = fallbackSeason
	}
	if ref.Episode <= 0 {
		ref.Episode = fallbackEpisode
	}
	return ref
}

// cleanTitle turns a raw release-name prefix into a display title.
func cleanTitle(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	// Dangling separators remain when the title is cut right before the
	// year: "Interstellar (" -> "Interstellar".
	s = strings.Trim(s, " -.(")
	if s == "" {
		return ""
	}
	// SHOUTING or fully lower-case releases become readable titles;
	// mixed case (real casing from the uploader) is preserved.
	if s == strings.ToUpper(s) || s == strings.ToLower(s) {
		words := strings.Fields(s)
		for i, w := range words {
			words[i] = capitalizeWord(w)
		}
		s = strings.Join(words, " ")
	}
	return s
}

func capitalizeWord(w string) string {
	if w == "" {
		return w
	}
	lower := strings.ToLower(w)
	return strings.ToUpper(lower[:1]) + lower[1:]
}

// stripExtension removes a short file extension but leaves names like
// "Part.2" alone (extensions must be at least two characters).
func stripExtension(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || len(name)-i-1 < 2 || len(name)-i-1 > 4 {
		return name
	}
	for _, r := range name[i+1:] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return name
		}
	}
	return name[:i]
}

// validEp guards the loose episode heuristic against absurd values; years
// never reach it because it is scoped to the region after the year.
func validEp(v int) bool { return v >= 1 && v <= 999 }

func atoi(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}
