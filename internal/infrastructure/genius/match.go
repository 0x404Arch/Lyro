package genius

import (
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"
	"unicode"

	"github.com/0x404Arch/lyro/internal/domain"
)

var (
	// ErrNoResults indicates that Genius returned no usable song hits.
	ErrNoResults = errors.New("no genius results")

	// ErrLowConfidence indicates that hits existed but none passed the
	// matching thresholds.
	ErrLowConfidence = errors.New("low confidence genius match")
)

// Candidate is a Genius song result mapped into Lyro's infrastructure layer.
// It never crosses into the application layer; the future lyrics adapter will
// compose Search and Match internally.
type Candidate struct {
	// ID is Genius's song identifier, retained for later lyrics work.
	ID int
	// Title is Genius's clean song title.
	Title string
	// TitleWithFeatured is the title including featured artists, when
	// Genius supplies it.
	TitleWithFeatured string
	// Artist is the primary artist, falling back to the combined credit.
	Artist string
	// FeaturedArtists lists featured artists in the order Genius supplied.
	FeaturedArtists []string
	// Album is the album name, when Genius supplies one.
	Album string
	// URL is the Genius song page URL.
	URL string
	// LyricsState records Genius's lyrics state for the future lyrics
	// milestone. It does not imply that lyrics are available to Lyro.
	LyricsState string
}

const (
	titleWeightArtistKnown = 0.65
	artistWeight           = 0.35

	tokenDiceWeight  = 0.70
	bigramDiceWeight = 0.30

	strongVersionPenalty = 0.30
	mediumVersionPenalty = 0.16
	maxVersionPenalty    = 0.45

	featuredMatchBonus = 0.03
	featuredMismatch   = -0.04

	minTitleScoreArtistKnown   = 0.55
	minTitleScoreArtistUnknown = 0.70
	minArtistScore             = 0.65
	minTotalArtistKnown        = 0.72
	minTotalArtistUnknown      = 0.82

	ambiguityMarginArtistKnown   = 0.08
	ambiguityMarginArtistUnknown = 0.10
)

type scoredCandidate struct {
	candidate   Candidate
	titleScore  float64
	artistScore float64
	total       float64
	versions    versionFlags
	artistKnown bool
}

// Match returns the single confident Genius candidate for song. It performs no
// I/O and never selects a candidate merely because Genius ordered it first.
//
// An artist credit carried by the title itself, such as "Artist - Song", is
// used for scoring when the song has no artist metadata.
//
// It returns an error wrapping domain.ErrSongNotFound when no candidate is
// plausible, and domain.ErrAmbiguousSongMatch when multiple candidates are
// equally plausible.
func Match(song domain.Song, candidates []Candidate) (Candidate, error) {
	if strings.TrimSpace(song.Title) == "" {
		return Candidate{}, fmt.Errorf("match genius song: %w", ErrEmptyQuery)
	}

	return selectMatch(deriveSong(song), candidates)
}

// selectMatch scores all candidates and returns the single confident match.
func selectMatch(song domain.Song, candidates []Candidate) (Candidate, error) {
	readings := interpretations(song)

	scored := make([]scoredCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate.Title) == "" {
			continue
		}
		scored = append(scored, bestReading(readings, candidate))
	}

	scored = dedupeCandidates(scored)
	if len(scored) == 0 {
		return Candidate{}, fmt.Errorf("match genius song: %w: %w", ErrNoResults, domain.ErrSongNotFound)
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].total != scored[j].total {
			return scored[i].total > scored[j].total
		}
		if scored[i].titleScore != scored[j].titleScore {
			return scored[i].titleScore > scored[j].titleScore
		}
		return scored[i].candidate.ID < scored[j].candidate.ID
	})

	accepted := make([]scoredCandidate, 0, len(scored))
	for _, candidate := range scored {
		if passesThresholds(candidate) {
			accepted = append(accepted, candidate)
		}
	}

	if len(accepted) == 0 {
		return Candidate{}, fmt.Errorf("match genius song: %w: %w", ErrLowConfidence, domain.ErrSongNotFound)
	}

	if len(accepted) > 1 {
		margin := ambiguityMarginArtistKnown
		if !accepted[0].artistKnown {
			margin = ambiguityMarginArtistUnknown
		}
		if accepted[0].total-accepted[1].total < margin {
			return Candidate{}, fmt.Errorf("match genius song: %w", domain.ErrAmbiguousSongMatch)
		}
	}

	return accepted[0].candidate, nil
}

// interpretations returns the plausible readings of a song title. YouTube titles
// place the artist and the song on either side of a separator, and promoter
// channels upload artist videos under their own name, so the channel cannot
// always confirm the orientation. Scoring keeps the reading that best explains
// each candidate, which means a wrong reading cannot win.
func interpretations(song domain.Song) []domain.Song {
	readings := []domain.Song{song}
	if strings.TrimSpace(song.Artist) != "" {
		return readings
	}

	prefix, rest, ok := splitArtistPrefix(song.Title)
	if !ok {
		return readings
	}

	readings = append(readings, withCredit(song, rest, prefix))
	if !isNonIdentitySegment(rest) {
		readings = append(readings, withCredit(song, prefix, rest))
	}

	return readings
}

// withCredit returns a reading of song with a title and artist taken from either
// side of the separator.
func withCredit(song domain.Song, title, artist string) domain.Song {
	derived := song
	derived.Title = strings.TrimSpace(title)
	derived.Artist = artistCredit(artist)

	return derived
}

// artistCredit cleans a credit taken from a title so trailing packaging such as
// "(Official Video)" cannot dilute the artist comparison.
func artistCredit(credit string) string {
	return strings.TrimSpace(cleanTitle(credit))
}

// bestReading scores candidate under every reading and keeps the highest total.
func bestReading(readings []domain.Song, candidate Candidate) scoredCandidate {
	best := scoreCandidate(readings[0], candidate)
	for _, reading := range readings[1:] {
		if scored := scoreCandidate(reading, candidate); scored.total > best.total {
			best = scored
		}
	}

	return best
}

func scoreCandidate(song domain.Song, candidate Candidate) scoredCandidate {
	artistKnown := strings.TrimSpace(song.Artist) != ""

	title := titleScore(song.Title, candidate)
	artist := 0.0
	base := title
	if artistKnown {
		artist = artistScore(song.Artist, candidate)
		base = titleWeightArtistKnown*title + artistWeight*artist
	}

	queryVersions := extractVersionFlags(song.Title)
	candidateVersions := extractVersionFlags(candidate.Title + " " + candidate.TitleWithFeatured)
	total := base - versionPenalty(queryVersions, candidateVersions) + featuredAdjustment(song.Title, candidate)
	total = clamp(total, 0, 1)

	return scoredCandidate{
		candidate:   candidate,
		titleScore:  title,
		artistScore: artist,
		total:       total,
		versions:    candidateVersions,
		artistKnown: artistKnown,
	}
}

func passesThresholds(candidate scoredCandidate) bool {
	minTitle := minTitleScoreArtistUnknown
	minTotal := minTotalArtistUnknown
	if candidate.artistKnown {
		minTitle = minTitleScoreArtistKnown
		minTotal = minTotalArtistKnown
		if candidate.artistScore < minArtistScore {
			return false
		}
	}

	return candidate.titleScore >= minTitle && candidate.total >= minTotal
}

func dedupeCandidates(candidates []scoredCandidate) []scoredCandidate {
	seen := make(map[string]int, len(candidates))
	deduped := make([]scoredCandidate, 0, len(candidates))

	for _, candidate := range candidates {
		key := strings.Join([]string{
			normalize(candidate.candidate.Artist),
			normalize(candidate.candidate.Title),
			fmt.Sprint(candidate.versions),
		}, "|")

		index, ok := seen[key]
		if !ok {
			seen[key] = len(deduped)
			deduped = append(deduped, candidate)
			continue
		}

		if candidate.candidate.ID < deduped[index].candidate.ID {
			deduped[index] = candidate
		}
	}

	return deduped
}

func titleScore(songTitle string, candidate Candidate) float64 {
	queryTitle := cleanTitle(songTitle)
	best := similarity(queryTitle, candidate.Title)

	if candidate.Title == "" || hasFeatureMarker(songTitle) {
		if candidate.TitleWithFeatured != "" {
			best = maxFloat(best, similarity(queryTitle, candidate.TitleWithFeatured))
		}
	}

	return best
}

// featuredArtistWeight discounts a candidate whose only match is a featured
// credit. A cover that lists the original artist as a guest must not tie with
// the original recording.
const featuredArtistWeight = 0.5

// artistScore measures how well the supplied credit matches the candidate's
// primary artist. Featured credits are compared too, but only partially, so a
// collaboration still matches while a cover does not.
func artistScore(input string, candidate Candidate) float64 {
	input = strings.TrimSpace(input)
	if input == "" {
		return 0
	}

	primary := nameSimilarity(input, candidate.Artist)

	featured := 0.0
	for _, name := range candidateFeaturedNames(candidate) {
		featured = maxFloat(featured, nameSimilarity(input, name))
	}

	return maxFloat(primary, featuredArtistWeight*featured)
}

// nameSimilarity compares a supplied artist credit with one candidate name. It
// tolerates collaboration lists, a leading "The" and punctuation differences.
func nameSimilarity(input, name string) float64 {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}

	best := maxFloat(similarityWithThe(input, name), artistCoverage(input, name))
	for _, inputPart := range splitArtists(input) {
		for _, namePart := range splitArtists(name) {
			best = maxFloat(best, similarityWithThe(inputPart, namePart))
		}
	}

	return best
}

// artistCoverage measures how much of the supplied artist credit is present in
// the candidate's credit. It is asymmetric on purpose: a candidate may carry
// extra collaborators without ceasing to be the same artist.
func artistCoverage(input, candidate string) float64 {
	inputTokens := meaningfulArtistTokens(input)
	candidateTokens := meaningfulArtistTokens(candidate)
	if len(inputTokens) == 0 || len(candidateTokens) == 0 {
		return 0
	}

	available := make(map[string]struct{}, len(candidateTokens))
	for _, token := range candidateTokens {
		available[token] = struct{}{}
	}

	covered := 0
	for _, token := range inputTokens {
		if _, ok := available[token]; ok {
			covered++
		}
	}

	return float64(covered) / float64(len(inputTokens))
}

func meaningfulArtistTokens(s string) []string {
	tokens := unique(tokenize(s))
	meaningful := make([]string, 0, len(tokens))
	for _, token := range tokens {
		switch token {
		case "and", "the", "feat", "ft", "featuring":
			continue
		}
		meaningful = append(meaningful, token)
	}

	return meaningful
}

// candidateFeaturedNames lists the guest credits the candidate supplies,
// including those carried by the title rather than an explicit field.
func candidateFeaturedNames(candidate Candidate) []string {
	names := make([]string, 0, len(candidate.FeaturedArtists)+2)
	names = append(names, candidate.FeaturedArtists...)
	names = append(names, featuredNames(candidate.Title)...)
	names = append(names, featuredNames(candidate.TitleWithFeatured)...)

	return names
}

func splitArtists(s string) []string {
	replacer := strings.NewReplacer(
		"&", ",",
		"/", ",",
		";", ",",
		" and ", ",",
		" feat. ", ",",
		" feat ", ",",
		" ft. ", ",",
		" ft ", ",",
		" featuring ", ",",
	)

	parts := strings.Split(replacer.Replace(s), ",")
	artists := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			artists = append(artists, part)
		}
	}

	return artists
}

func similarityWithThe(a, b string) float64 {
	best := similarity(a, b)
	strippedA := stripLeadingThe(a)
	strippedB := stripLeadingThe(b)
	if strippedA != normalize(a) || strippedB != normalize(b) {
		best = maxFloat(best, similarity(strippedA, strippedB))
	}

	return best
}

func stripLeadingThe(s string) string {
	normalized := normalize(s)
	return strings.TrimPrefix(normalized, "the ")
}

func hasFeatureMarker(s string) bool {
	index, _, ok := featureMarker(s)
	return ok && index >= 0
}

func featuredNames(s string) []string {
	index, length, ok := featureMarker(s)
	if !ok {
		return nil
	}

	rest := s[index+length:]
	if end := strings.IndexAny(rest, ")]}["); end >= 0 {
		rest = rest[:end]
	}

	replacer := strings.NewReplacer(
		"&", ",",
		"/", ",",
		";", ",",
		" and ", ",",
		" x ", ",",
	)

	parts := strings.Split(replacer.Replace(rest), ",")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.TrimFunc(part, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
		if part != "" {
			names = append(names, part)
		}
	}

	return names
}

// featureMarkers are the credit markers YouTube and Genius use for featured
// artists, ordered so the longest spelling wins.
var featureMarkers = []string{"featuring", "feat.", "feat", "ft.", "ft"}

func featureMarker(s string) (index, length int, ok bool) {
	lower := strings.ToLower(s)
	bestIndex := -1
	bestLength := 0

	for _, marker := range featureMarkers {
		offset := 0
		for {
			found := strings.Index(lower[offset:], marker)
			if found == -1 {
				break
			}

			start := offset + found
			end := start + len(marker)
			beforeOK := start == 0 || !isASCIIWordByte(lower[start-1])
			afterOK := end == len(lower) || !isASCIIWordByte(lower[end])

			if beforeOK && afterOK && (bestIndex == -1 || start < bestIndex) {
				bestIndex = start
				bestLength = len(marker)
			}

			offset = end
		}
	}

	if bestIndex == -1 {
		return 0, 0, false
	}

	return bestIndex, bestLength, true
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func featuredAdjustment(songTitle string, candidate Candidate) float64 {
	queryNames := featuredNames(songTitle)
	candidateNames := append([]string{}, candidate.FeaturedArtists...)
	candidateNames = append(candidateNames, featuredNames(candidate.Title)...)
	candidateNames = append(candidateNames, featuredNames(candidate.TitleWithFeatured)...)

	if len(queryNames) == 0 && len(candidateNames) == 0 {
		return 0
	}
	if len(queryNames) == 0 || len(candidateNames) == 0 {
		return featuredMismatch
	}

	best := 0.0
	for _, queryName := range queryNames {
		for _, candidateName := range candidateNames {
			best = maxFloat(best, similarity(queryName, candidateName))
		}
	}

	if best >= 0.5 {
		return featuredMatchBonus
	}

	return featuredMismatch
}

func versionPenalty(query, candidate versionFlags) float64 {
	difference := query ^ candidate
	penalty := 0.0

	for flag := versionFlags(1); flag != 0; flag <<= 1 {
		if difference&flag == 0 {
			continue
		}
		penalty += versionWeight(flag)
	}

	return minFloat(penalty, maxVersionPenalty)
}

func versionWeight(flag versionFlags) float64 {
	switch flag {
	case versionExtended, versionRadioEdit, versionEdit, versionReverb:
		return mediumVersionPenalty
	default:
		return strongVersionPenalty
	}
}

// normalize lowercases text and reduces it to space-separated words. It keeps
// Unicode letters and digits and deliberately performs no transliteration.
func normalize(s string) string {
	s = html.UnescapeString(s)
	s = strings.NewReplacer(
		"\u2019", "'",
		"\u2018", "'",
		"\u201c", "\"",
		"\u201d", "\"",
		"\u2013", "-",
		"\u2014", "-",
		"\u2212", "-",
	).Replace(s)
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ReplaceAll(s, "'", "")

	return foldWords(s)
}

func tokenize(s string) []string {
	return strings.Fields(normalize(s))
}

func bigrams(s string) []string {
	runes := []rune(strings.ReplaceAll(normalize(s), " ", ""))
	if len(runes) == 0 {
		return nil
	}
	if len(runes) == 1 {
		return []string{string(runes)}
	}

	grams := make([]string, 0, len(runes)-1)
	for i := 0; i+1 < len(runes); i++ {
		grams = append(grams, string(runes[i:i+2]))
	}

	return grams
}

func similarity(a, b string) float64 {
	normalizedA := normalize(a)
	normalizedB := normalize(b)
	if normalizedA == normalizedB {
		return 1
	}
	if strings.ReplaceAll(normalizedA, " ", "") == strings.ReplaceAll(normalizedB, " ", "") {
		return 1
	}

	tokenScore := diceCounts(counts(unique(tokenize(normalizedA))), counts(unique(tokenize(normalizedB))))
	bigramScore := diceCounts(counts(bigrams(normalizedA)), counts(bigrams(normalizedB)))

	return tokenDiceWeight*tokenScore + bigramDiceWeight*bigramScore
}

func unique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))

	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}

	return result
}

func counts(values []string) map[string]int {
	counted := make(map[string]int, len(values))
	for _, value := range values {
		counted[value]++
	}

	return counted
}

func diceCounts(a, b map[string]int) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	totalA := 0
	for _, count := range a {
		totalA += count
	}
	totalB := 0
	for _, count := range b {
		totalB += count
	}

	overlap := 0
	for value, countA := range a {
		if countB, ok := b[value]; ok {
			overlap += minInt(countA, countB)
		}
	}

	return 2 * float64(overlap) / float64(totalA+totalB)
}

func clamp(value, low, high float64) float64 {
	return minFloat(maxFloat(value, low), high)
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
