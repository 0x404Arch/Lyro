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

// buildQuery derives a Genius search query from song. It uses the title and the
// artist credit carried by the metadata or by the title itself.
func buildQuery(song domain.Song) (query, error) {
	derived := deriveSong(song)
	title := strings.TrimSpace(derived.Title)
	if title == "" {
		return query{}, fmt.Errorf("build genius query: %w", ErrEmptyQuery)
	}

	cleaned := cleanTitle(title)
	if cleaned == "" {
		cleaned = title
	}

	q := query{
		title:  cleaned,
		artist: strings.TrimSpace(derived.Artist),
	}
	if strings.TrimSpace(q.string()) == "" {
		return query{}, fmt.Errorf("build genius query: %w", ErrEmptyQuery)
	}

	return q, nil
}

// buildFallbackQuery returns a looser query for the same song. It keeps only the
// song part of the title with every bracketed group removed, because Genius
// matches phrases literally and a parenthetical the primary query retained can
// suppress every hit. It reports false when the looser query adds nothing.
func buildFallbackQuery(song domain.Song, primary query) (query, bool) {
	derived := deriveSong(song)

	segments := separatorSegments(derived.Title)
	if len(segments) == 0 {
		return query{}, false
	}

	// A leading segment is an artist credit unless the channel confirmed it,
	// in which case deriveSong already moved it to the artist.
	title := segments[0]
	if len(segments) > 1 {
		title = strings.Join(segments[1:], " ")
	}

	core := strings.Join(strings.Fields(removeBracketedGroups(title, nil)), " ")
	if core == "" {
		return query{}, false
	}

	fallback := query{title: core, artist: strings.TrimSpace(derived.Artist)}
	if fallback.string() == primary.string() {
		return query{}, false
	}

	return fallback, true
}

// deriveSong splits a YouTube-style "<artist> - <title>" into an artist credit
// and a song title.
//
// The split is only made when the leading segment names the video's channel and
// the remainder still carries the song identity, so a title that merely
// contains a dash is left alone. A channel is never used as the artist on its
// own: it only confirms a credit the title already states.
func deriveSong(song domain.Song) domain.Song {
	if strings.TrimSpace(song.Artist) != "" {
		return song
	}

	prefix, rest, ok := splitArtistPrefix(song.Title)
	if !ok {
		return song
	}
	if isNonIdentitySegment(rest) {
		return song
	}
	if !channelMatchesPrefix(prefix, song.Channel) {
		return song
	}

	derived := song
	derived.Title = rest
	derived.Artist = artistCredit(prefix)

	return derived
}

// splitArtistPrefix splits title at its first artist/title separator.
func splitArtistPrefix(title string) (prefix, rest string, ok bool) {
	lowered := strings.ToLower(title)
	bestIndex := -1
	bestSeparator := ""

	for _, separator := range titleSeparators {
		index := strings.Index(lowered, separator)
		if index == -1 || (bestIndex != -1 && index >= bestIndex) {
			continue
		}
		bestIndex = index
		bestSeparator = separator
	}

	if bestIndex <= 0 {
		return "", "", false
	}

	prefix = strings.TrimSpace(title[:bestIndex])
	rest = strings.TrimSpace(title[bestIndex+len(bestSeparator):])
	if prefix == "" || rest == "" {
		return "", "", false
	}

	return prefix, rest, true
}

// channelMatchesPrefix reports whether a leading title segment names the video's
// channel. Channel names carry packaging noise such as "VEVO" and "Official", and
// YouTube often shortens the credit in the title, so the comparison ignores
// spaces and trailing packaging words.
func channelMatchesPrefix(prefix, channel string) bool {
	prefix = compact(prefix)
	channel = compact(trimChannelPackaging(channel))
	if prefix == "" || channel == "" {
		return false
	}
	if prefix == channel {
		return true
	}
	if len(prefix) < 4 {
		return false
	}

	return strings.HasPrefix(channel, prefix) || strings.HasPrefix(prefix, channel)
}

// compact lowercases s and removes everything that is not a letter or digit.
func compact(s string) string {
	return strings.ReplaceAll(foldWords(s), " ", "")
}

// channelPackagingSuffixes are the words YouTube appends to artist channels.
// They carry no artist identity and are stripped before comparing names.
var channelPackagingSuffixes = []string{
	"vevo", "official", "topic", "music", "records", "channel", "tv", "youtube",
}

// trimChannelPackaging removes trailing packaging words such as "Official" from
// a channel name. Words are removed from a space-free form, so callers compare
// the result with compact.
func trimChannelPackaging(channel string) string {
	trimmed := compact(channel)

	for {
		stripped := false
		for _, suffix := range channelPackagingSuffixes {
			if len(trimmed) <= len(suffix) || !strings.HasSuffix(trimmed, suffix) {
				continue
			}
			trimmed = strings.TrimSuffix(trimmed, suffix)
			stripped = true
		}
		if !stripped {
			return trimmed
		}
	}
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

// titleSeparators are the delimiters YouTube titles use between a leading
// artist credit, the song title and trailing packaging such as "Official Video".
var titleSeparators = []string{" - ", " – ", " — ", " | ", " ~ ", " / ", " • "}

// nonIdentityWords describe a video's format or release packaging rather than
// the song itself. A bracketed group or trailing segment made up only of these
// words carries no song identity and is dropped from the search title. Version
// indicators such as live, remix and acoustic are deliberately absent.
var nonIdentityWords = map[string]struct{}{
	"official":   {},
	"music":      {},
	"video":      {},
	"audio":      {},
	"lyric":      {},
	"lyrics":     {},
	"visualizer": {},
	"visualiser": {},
	"clip":       {},
	"mv":         {},
	"m":          {},
	"v":          {},
	"hd":         {},
	"hq":         {},
	"uhd":        {},
	"4k":         {},
	"8k":         {},
	"remaster":   {},
	"remastered": {},
	"stereo":     {},
	"mono":       {},
	"explicit":   {},
	"clean":      {},
	"color":      {},
	"colour":     {},
	"full":       {},
}

// cleanTitle removes only conservative, non-content segments from title. It
// preserves version wording such as live, remix, acoustic and cover.
func cleanTitle(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ""
	}

	cleaned := removeBracketedGroups(trimmed, isNonIdentitySegment)
	cleaned = removeTrailingNoiseSegments(cleaned)
	cleaned = removeFeaturedCredits(cleaned)
	cleaned = strings.Join(strings.Fields(cleaned), " ")

	if cleaned == "" {
		return trimmed
	}

	return cleaned
}

// removeBracketedGroups drops parenthesised, bracketed or braced groups. A nil
// drop function removes every group.
func removeBracketedGroups(s string, drop func(string) bool) string {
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
		if drop == nil || drop(content) {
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
	for {
		trimmed := strings.TrimSpace(s)
		changed := false

		for _, separator := range titleSeparators {
			index := strings.LastIndex(trimmed, separator)
			if index == -1 {
				continue
			}

			tail := strings.TrimSpace(trimmed[index+len(separator):])
			if isNonIdentitySegment(tail) {
				s = strings.TrimSpace(trimmed[:index])
				changed = true
				break
			}
		}

		if !changed {
			return s
		}
	}
}

// removeFeaturedCredits drops "feat." and "ft." credits from a title. The
// credits remain available to matching through featuredNames, which reads the
// raw title, so removing them here only keeps the search text clean.
func removeFeaturedCredits(s string) string {
	// Bracketed credits are explicit, so they are dropped wherever they appear.
	withoutBrackets := removeBracketedGroups(s, hasFeatureMarker)

	// Outside brackets a credit belongs to the segment it sits in: in
	// "Artist ft. Guest - Song" it credits the artist, while in
	// "Artist - Song ft. Guest" it credits the song. Only the text after the
	// last separator is truncated.
	if index, ok := lastSeparatorIndex(withoutBrackets); ok {
		return withoutBrackets[:index] + cutFeaturedTail(withoutBrackets[index:])
	}

	return cutFeaturedTail(withoutBrackets)
}

// lastSeparatorIndex returns the offset just past the last artist/title
// separator.
func lastSeparatorIndex(s string) (int, bool) {
	best := -1
	bestLength := 0

	for _, separator := range titleSeparators {
		index := strings.LastIndex(s, separator)
		if index == -1 || index < best {
			continue
		}
		best = index
		bestLength = len(separator)
	}

	if best == -1 {
		return 0, false
	}

	return best + bestLength, true
}

// cutFeaturedTail truncates s at the first feature marker outside brackets.
func cutFeaturedTail(s string) string {
	lowered := strings.ToLower(s)

	depth := 0
	for index, r := range s {
		switch r {
		case '(':
			depth++
		case '[':
			depth++
		case '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		}
		if depth != 0 {
			continue
		}
		if hasFeatureMarkerAt(lowered, index) {
			return strings.TrimSpace(s[:index])
		}
	}

	return strings.TrimSpace(s)
}

// hasFeatureMarkerAt reports whether a feature marker starts at index in the
// already-lowercased text.
func hasFeatureMarkerAt(lowered string, index int) bool {
	for _, marker := range featureMarkers {
		if !strings.HasPrefix(lowered[index:], marker) {
			continue
		}

		end := index + len(marker)
		beforeOK := index == 0 || !isASCIIWordByte(lowered[index-1])
		afterOK := end == len(lowered) || !isASCIIWordByte(lowered[end])
		if beforeOK && afterOK {
			return true
		}
	}

	return false
}

// isNonIdentitySegment reports whether s is made up only of packaging words and
// release numbers.
func isNonIdentitySegment(s string) bool {
	words := strings.Fields(foldWords(s))
	if len(words) == 0 {
		return false
	}

	for _, word := range words {
		if isAllDigits(word) {
			continue
		}
		if _, ok := nonIdentityWords[word]; !ok {
			return false
		}
	}

	return true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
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
	replaced := s
	for _, separator := range titleSeparators {
		replaced = strings.ReplaceAll(replaced, separator, "\n")
	}

	return strings.Split(replaced, "\n")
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
