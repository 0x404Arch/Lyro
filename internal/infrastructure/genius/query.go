package genius

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/0x404Arch/lyro/internal/domain"
)

// ErrEmptyQuery indicates that a song did not provide a usable search title.
var ErrEmptyQuery = errors.New("empty genius search query")

// maxQueryRunes bounds the outbound search query without splitting a rune.
const maxQueryRunes = 300

// query is the search text derived from a song's metadata. The artist is kept
// separate so it can be omitted when unknown rather than guessed.
type query struct {
	title  string
	artist string
}

// buildQuery derives a Genius search query from song. It uses the title and a
// confidently known artist; the YouTube channel is never treated as the artist.
func buildQuery(song domain.Song) (query, error) {
	title := strings.TrimSpace(song.Title)
	if title == "" {
		return query{}, fmt.Errorf("build genius query: %w", ErrEmptyQuery)
	}

	cleaned := cleanTitle(title)
	if cleaned == "" {
		cleaned = title
	}

	q := query{
		title:  cleaned,
		artist: strings.TrimSpace(song.Artist),
	}
	if strings.TrimSpace(q.string()) == "" {
		return query{}, fmt.Errorf("build genius query: %w", ErrEmptyQuery)
	}

	return q, nil
}

// String returns the outbound query text.
func (q query) string() string {
	parts := make([]string, 0, 2)
	if q.title != "" {
		parts = append(parts, q.title)
	}
	if q.artist != "" {
		parts = append(parts, q.artist)
	}

	return truncateRunes(strings.Join(parts, " "), maxQueryRunes)
}

// titleNoise is the set of full parenthesised, bracketed or trailing segments
// that carry no song identity. Version indicators are deliberately absent.
var titleNoise = map[string]struct{}{
	"official video":       {},
	"official music video": {},
	"official audio":       {},
	"official lyric video": {},
	"lyric video":          {},
	"lyrics":               {},
	"visualizer":           {},
	"audio":                {},
	"video":                {},
	"mv":                   {},
	"m v":                  {},
	"hd":                   {},
	"4k":                   {},
	"8k":                   {},
	"explicit":             {},
}

// cleanTitle removes only conservative, non-content segments from title. It
// preserves version wording such as live, remix, acoustic, cover and feat.
func cleanTitle(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ""
	}

	cleaned := removeNoiseBrackets(trimmed)
	cleaned = removeTrailingNoiseSegments(cleaned)
	cleaned = strings.Join(strings.Fields(cleaned), " ")

	if cleaned == "" {
		return trimmed
	}

	return cleaned
}

// removeNoiseBrackets drops parenthesised, bracketed or braced groups whose
// entire content is a known noise phrase. Groups containing version words are
// retained.
func removeNoiseBrackets(s string) string {
	var b strings.Builder
	runes := []rune(s)

	for i := 0; i < len(runes); i++ {
		open := runes[i]
		close, ok := matchingBracket(open)
		if !ok {
			b.WriteRune(open)
			continue
		}

		end := indexRune(runes, close, i+1)
		if end == -1 {
			b.WriteRune(open)
			continue
		}

		content := string(runes[i+1 : end])
		if isNoiseSegment(content) {
			// Keep adjacent words separated when a noise group sits between
			// them, for example "Song[HD]Remix".
			b.WriteByte(' ')
			i = end
			continue
		}

		b.WriteString(string(runes[i : end+1]))
		i = end
	}

	return b.String()
}

func matchingBracket(r rune) (rune, bool) {
	switch r {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	default:
		return 0, false
	}
}

func indexRune(runes []rune, target rune, start int) int {
	for i := start; i < len(runes); i++ {
		if runes[i] == target {
			return i
		}
	}

	return -1
}

// removeTrailingNoiseSegments drops separator-delimited trailing noise phrases
// such as "Song - Official Video". Middle segments are always preserved.
func removeTrailingNoiseSegments(s string) string {
	separators := []string{" - ", " | ", " / ", " ~ "}

	for {
		trimmed := strings.TrimSpace(s)
		changed := false

		for _, sep := range separators {
			idx := strings.LastIndex(trimmed, sep)
			if idx == -1 {
				continue
			}

			tail := strings.TrimSpace(trimmed[idx+len(sep):])
			if isNoiseSegment(tail) {
				s = strings.TrimSpace(trimmed[:idx])
				changed = true
				break
			}
		}

		if !changed {
			return s
		}
	}
}

func isNoiseSegment(s string) bool {
	_, ok := titleNoise[foldWords(s)]
	return ok
}

// foldWords lowercases s and turns every non-letter, non-digit rune into a
// space, collapsing whitespace. It is the shared primitive for version
// detection and matching normalization.
func foldWords(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}

	return strings.Join(strings.Fields(b.String()), " ")
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}

	return string(runes[:limit])
}

// versionFlags is a bitmask so version comparisons are deterministic and do
// not depend on map iteration order.
type versionFlags uint16

const (
	versionLive versionFlags = 1 << iota
	versionAcoustic
	versionUnplugged
	versionRemix
	versionCover
	versionInstrumental
	versionKaraoke
	versionDemo
	versionSpedUp
	versionSlowed
	versionNightcore
	versionEightD
	versionExtended
	versionRadioEdit
	versionEdit
	versionReverb
)

type versionPhrase struct {
	phrase string
	flag   versionFlags
}

var contextualVersionPhrases = []versionPhrase{
	{phrase: "live", flag: versionLive},
	{phrase: "acoustic", flag: versionAcoustic},
	{phrase: "unplugged", flag: versionUnplugged},
	{phrase: "remix", flag: versionRemix},
	{phrase: "remixed", flag: versionRemix},
	{phrase: "remixes", flag: versionRemix},
	{phrase: "cover", flag: versionCover},
	{phrase: "instrumental", flag: versionInstrumental},
	{phrase: "karaoke", flag: versionKaraoke},
	{phrase: "demo", flag: versionDemo},
	{phrase: "sped up", flag: versionSpedUp},
	{phrase: "slowed down", flag: versionSlowed},
	{phrase: "slowed", flag: versionSlowed},
	{phrase: "nightcore", flag: versionNightcore},
	{phrase: "8d", flag: versionEightD},
	{phrase: "extended mix", flag: versionExtended},
	{phrase: "extended version", flag: versionExtended},
	{phrase: "extended", flag: versionExtended},
	{phrase: "radio edit", flag: versionRadioEdit},
	{phrase: "edit", flag: versionEdit},
	{phrase: "reverb", flag: versionReverb},
}

// unbracketedVersionPhrases are strong indicators that are almost never part
// of a song's real title. Bare live, cover and acoustic are intentionally
// excluded: "Live Forever" and "Cover Me" are titles, not version markers.
var unbracketedVersionPhrases = []versionPhrase{
	{phrase: "remix", flag: versionRemix},
	{phrase: "remixed", flag: versionRemix},
	{phrase: "remixes", flag: versionRemix},
	{phrase: "sped up", flag: versionSpedUp},
	{phrase: "slowed", flag: versionSlowed},
	{phrase: "nightcore", flag: versionNightcore},
	{phrase: "8d", flag: versionEightD},
	{phrase: "radio edit", flag: versionRadioEdit},
	{phrase: "live at", flag: versionLive},
	{phrase: "live from", flag: versionLive},
	{phrase: "live version", flag: versionLive},
}

// extractVersionFlags detects version indicators contextually. Weak markers
// are accepted only from bracketed segments or text after a separator.
func extractVersionFlags(s string) versionFlags {
	var flags versionFlags

	for _, segment := range bracketedSegments(s) {
		flags |= flagsIn(segment, contextualVersionPhrases)
	}

	for i, segment := range separatorSegments(s) {
		if i == 0 {
			continue
		}
		flags |= flagsIn(segment, contextualVersionPhrases)
	}

	flags |= flagsIn(s, unbracketedVersionPhrases)

	if flags&versionRadioEdit != 0 {
		flags &^= versionEdit
	}

	return flags
}

func bracketedSegments(s string) []string {
	var segments []string
	runes := []rune(s)

	for i := 0; i < len(runes); i++ {
		close, ok := matchingBracket(runes[i])
		if !ok {
			continue
		}

		end := indexRune(runes, close, i+1)
		if end == -1 {
			continue
		}

		segments = append(segments, string(runes[i+1:end]))
		i = end
	}

	return segments
}

func separatorSegments(s string) []string {
	replacer := strings.NewReplacer(
		" - ", "\n",
		" | ", "\n",
		" / ", "\n",
		" ~ ", "\n",
	)

	return strings.Split(replacer.Replace(s), "\n")
}

func flagsIn(s string, phrases []versionPhrase) versionFlags {
	tokens := strings.Fields(foldWords(s))
	var flags versionFlags

	for _, candidate := range phrases {
		if containsPhrase(tokens, candidate.phrase) {
			flags |= candidate.flag
		}
	}

	return flags
}

func containsPhrase(tokens []string, phrase string) bool {
	needle := strings.Fields(phrase)
	if len(needle) == 0 || len(needle) > len(tokens) {
		return false
	}

	for i := 0; i+len(needle) <= len(tokens); i++ {
		matched := true
		for j, word := range needle {
			if tokens[i+j] != word {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}
