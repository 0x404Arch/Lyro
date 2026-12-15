package genius

import (
	"errors"
	"reflect"
	"testing"

	"github.com/0x404Arch/lyro/internal/domain"
)

func TestNormalize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "case and whitespace", input: "  Don’t  Stop Me Now ", want: "dont stop me now"},
		{name: "ampersand", input: "Rock & Roll", want: "rock and roll"},
		{name: "html entity", input: "Rock &amp; Roll", want: "rock and roll"},
		{name: "dashes", input: "Hello—World!", want: "hello world"},
		{name: "unicode letters", input: "Beyoncé", want: "beyoncé"},
		{name: "collapses whitespace", input: "hello   world", want: "hello world"},
		{name: "empty", input: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := normalize(tt.input); got != tt.want {
				t.Fatalf("normalize(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSimilarity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    string
		b    string
		want float64
	}{
		{name: "identical after normalization", a: "Don't Stop", b: "Dont Stop", want: 1},
		{name: "both empty", a: "", b: "", want: 1},
		{name: "one empty", a: "", b: "Song", want: 0},
		{name: "different", a: "Song A", b: "Song B", want: 0.575},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := similarity(tt.a, tt.b)
			if !almostEqual(got, tt.want) {
				t.Fatalf("similarity(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
			if !almostEqual(got, similarity(tt.b, tt.a)) {
				t.Fatalf("similarity is not symmetric: %v vs %v", got, similarity(tt.b, tt.a))
			}
		})
	}

	if got := similarity("Song", "Song (Live)"); got >= 1 {
		t.Fatalf("similarity with a version suffix = %v, want less than 1", got)
	}
}

func TestBigramsHandlesUnicode(t *testing.T) {
	t.Parallel()

	got := bigrams("éa")
	want := []string{"éa"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bigrams() = %v, want %v", got, want)
	}
}

func TestFeaturedNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{name: "feat with ampersand", input: "Song (feat. A & B)", want: []string{"A", "B"}},
		{name: "ft with comma", input: "Song ft. A, B", want: []string{"A", "B"}},
		{name: "featuring", input: "Song featuring A", want: []string{"A"}},
		{name: "feat with and", input: "Song feat. A and B", want: []string{"A", "B"}},
		{name: "bracketed then version", input: "Song (feat. A) [Live]", want: []string{"A"}},
		{name: "feat then version", input: "Song feat. A [Live]", want: []string{"A"}},
		{name: "no marker", input: "Soft", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := featuredNames(tt.input); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("featuredNames(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestVersionPenalty(t *testing.T) {
	t.Parallel()

	if got := versionPenalty(versionLive, versionLive); got != 0 {
		t.Fatalf("versionPenalty(live, live) = %v, want 0", got)
	}
	if got := versionPenalty(versionLive, 0); !almostEqual(got, strongVersionPenalty) {
		t.Fatalf("versionPenalty(live, none) = %v, want %v", got, strongVersionPenalty)
	}
	if got := versionPenalty(versionLive|versionAcoustic, 0); !almostEqual(got, maxVersionPenalty) {
		t.Fatalf("versionPenalty caps at %v, got %v", maxVersionPenalty, got)
	}
}

func TestSelectMatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		song       domain.Song
		candidates []Candidate
		wantID     int
		wantErr    error
	}{
		{
			name:       "exact title and artist",
			song:       domain.Song{Title: "Bohemian Rhapsody", Artist: "Queen"},
			candidates: []Candidate{{ID: 1, Title: "Bohemian Rhapsody", Artist: "Queen"}},
			wantID:     1,
		},
		{
			name:       "exact title without artist",
			song:       domain.Song{Title: "Bohemian Rhapsody"},
			candidates: []Candidate{{ID: 1, Title: "Bohemian Rhapsody", Artist: "Queen"}},
			wantID:     1,
		},
		{
			name: "better later result wins",
			song: domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name (Live)", Artist: "Artist"},
				{ID: 2, Title: "Song Name", Artist: "Artist"},
			},
			wantID: 2,
		},
		{
			name:       "wrong artist is rejected",
			song:       domain.Song{Title: "Song Name", Artist: "Artist A"},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "Artist B"}},
			wantErr:    ErrLowConfidence,
		},
		{
			name: "same title different artists without artist metadata is ambiguous",
			song: domain.Song{Title: "Song Name"},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name", Artist: "Artist A"},
				{ID: 2, Title: "Song Name", Artist: "Artist B"},
			},
			wantErr: domain.ErrAmbiguousSongMatch,
		},
		{
			name: "leading the is not a difference",
			song: domain.Song{Title: "Song Name", Artist: "The Artist"},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name", Artist: "The Artist"},
				{ID: 2, Title: "Song Name", Artist: "Artist"},
			},
			wantErr: domain.ErrAmbiguousSongMatch,
		},
		{
			name:       "live version does not match studio title",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name (Live)", Artist: "Artist"}},
			wantErr:    ErrLowConfidence,
		},
		{
			name:       "shared live version matches",
			song:       domain.Song{Title: "Song Name (Live)", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name (Live)", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name:       "live forever is not a version marker",
			song:       domain.Song{Title: "Live Forever", Artist: "Oasis"},
			candidates: []Candidate{{ID: 1, Title: "Live Forever", Artist: "Oasis"}},
			wantID:     1,
		},
		{
			name:       "live forever does not match a live version",
			song:       domain.Song{Title: "Live Forever", Artist: "Oasis"},
			candidates: []Candidate{{ID: 1, Title: "Live Forever (Live)", Artist: "Oasis"}},
			wantErr:    ErrLowConfidence,
		},
		{
			name:       "remix version does not match studio title",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name (Remix)", Artist: "Artist"}},
			wantErr:    ErrLowConfidence,
		},
		{
			name:       "shared remix version matches",
			song:       domain.Song{Title: "Song Name (Remix)", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name (Remix)", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name: "featured artist matches title with featured",
			song: domain.Song{Title: "Song Name (feat. Other)", Artist: "Artist"},
			candidates: []Candidate{{
				ID:                1,
				Title:             "Song Name",
				TitleWithFeatured: "Song Name (feat. Other)",
				Artist:            "Artist",
				FeaturedArtists:   []string{"Other"},
			}},
			wantID: 1,
		},
		{
			name: "collaboration credit matches primary and featured",
			song: domain.Song{Title: "Song Name", Artist: "Artist A & Artist B"},
			candidates: []Candidate{{
				ID:              1,
				Title:           "Song Name",
				Artist:          "Artist A",
				FeaturedArtists: []string{"Artist B"},
			}},
			wantID: 1,
		},
		{
			name:       "punctuation-only artist difference matches",
			song:       domain.Song{Title: "Song Name", Artist: "AC/DC"},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "ACDC"}},
			wantID:     1,
		},
		{
			name:       "official video noise is ignored",
			song:       domain.Song{Title: "Song Name (Official Video)", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name: "title artist credit is used when metadata has none",
			song: domain.Song{
				Title:   "Artist - Song Name (Official Video) (4K Remaster)",
				Channel: "ArtistVEVO",
			},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name: "title artist credit rejects a different artist",
			song: domain.Song{
				Title:   "Artist A - Song Name",
				Channel: "Artist A",
			},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name", Artist: "Artist B"},
				{ID: 2, Title: "Song Name (Remix)", Artist: "Artist A"},
			},
			wantErr: ErrLowConfidence,
		},
		{
			name: "promoter channel upload matches through the title credit",
			song: domain.Song{
				Title:   "Artist - Song Name [Official Lyric Video]",
				Channel: "Promoter",
			},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name", Artist: "Artist"},
				{ID: 2, Title: "Artist - Song Name (Traduction Française)", Artist: "Genius traductions françaises"},
			},
			wantID: 1,
		},
		{
			name: "song first title still matches the credited artist",
			song: domain.Song{
				Title:   "Song Name | Artist",
				Channel: "Some Uploader",
			},
			candidates: []Candidate{
				{ID: 1, Title: "Song Name", Artist: "Artist"},
				{ID: 2, Title: "Song Name", Artist: "Other"},
			},
			wantID: 1,
		},
		{
			name: "packaging only bracket is ignored",
			song: domain.Song{
				Title:   "Song Name (Official Video Remastered)",
				Channel: "Artist",
			},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name: "featured credit in the title still matches",
			song: domain.Song{
				Title: "Song Name ft. Other Artist",
			},
			candidates: []Candidate{{
				ID:                1,
				Title:             "Song Name",
				TitleWithFeatured: "Song Name (feat. Other Artist)",
				Artist:            "Artist",
				FeaturedArtists:   []string{"Other Artist"},
			}},
			wantID: 1,
		},
		{
			name: "duplicate hits keep the lowest id",
			song: domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{
				{ID: 5, Title: "Song Name", Artist: "Artist"},
				{ID: 2, Title: "Song Name", Artist: "Artist"},
			},
			wantID: 2,
		},
		{
			name:       "remaster is not a version mismatch",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name (Remastered)", Artist: "Artist"}},
			wantID:     1,
		},
		{
			name:       "blank song title",
			song:       domain.Song{Title: "   ", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Song Name", Artist: "Artist"}},
			wantErr:    ErrEmptyQuery,
		},
		{
			name:       "no candidates",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: nil,
			wantErr:    ErrNoResults,
		},
		{
			name:       "blank candidate titles",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "   "}},
			wantErr:    ErrNoResults,
		},
		{
			name:       "distinct title is low confidence",
			song:       domain.Song{Title: "Song Name", Artist: "Artist"},
			candidates: []Candidate{{ID: 1, Title: "Completely Different", Artist: "Artist"}},
			wantErr:    ErrLowConfidence,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Match(tt.song, tt.candidates)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("selectMatch() error = %v, want errors.Is(..., %v)", err, tt.wantErr)
				}
				if !reflect.DeepEqual(got, Candidate{}) {
					t.Fatalf("selectMatch() candidate = %+v on error, want zero value", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("selectMatch() unexpected error: %v", err)
			}
			if got.ID != tt.wantID {
				t.Fatalf("selectMatch().ID = %d, want %d", got.ID, tt.wantID)
			}
		})
	}
}

func TestSelectMatchNoResultsWrapsDomainSentinel(t *testing.T) {
	t.Parallel()

	_, err := Match(domain.Song{Title: "Song"}, nil)
	if !errors.Is(err, ErrNoResults) {
		t.Fatalf("error = %v, want errors.Is(..., ErrNoResults)", err)
	}
	if !errors.Is(err, domain.ErrSongNotFound) {
		t.Fatalf("error = %v, want errors.Is(..., domain.ErrSongNotFound)", err)
	}
}

func TestSelectMatchLowConfidenceWrapsDomainSentinel(t *testing.T) {
	t.Parallel()

	_, err := Match(
		domain.Song{Title: "Song", Artist: "Artist"},
		[]Candidate{{ID: 1, Title: "Different", Artist: "Other"}},
	)
	if !errors.Is(err, ErrLowConfidence) {
		t.Fatalf("error = %v, want errors.Is(..., ErrLowConfidence)", err)
	}
	if !errors.Is(err, domain.ErrSongNotFound) {
		t.Fatalf("error = %v, want errors.Is(..., domain.ErrSongNotFound)", err)
	}
}

func TestSelectMatchIsDeterministic(t *testing.T) {
	t.Parallel()

	song := domain.Song{Title: "Song Name", Artist: "Artist"}
	candidates := []Candidate{
		{ID: 1, Title: "Song Name", Artist: "Artist"},
		{ID: 2, Title: "Song Name (Live)", Artist: "Artist"},
	}

	first, err := Match(song, candidates)
	if err != nil {
		t.Fatalf("first selectMatch() unexpected error: %v", err)
	}

	for i := 0; i < 20; i++ {
		got, err := Match(song, candidates)
		if err != nil {
			t.Fatalf("selectMatch() unexpected error on run %d: %v", i, err)
		}
		if got.ID != first.ID {
			t.Fatalf("selectMatch() run %d returned ID %d, want %d", i, got.ID, first.ID)
		}
	}
}

func almostEqual(a, b float64) bool {
	const epsilon = 1e-9
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < epsilon
}
