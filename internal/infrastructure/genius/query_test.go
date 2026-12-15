package genius

import (
	"errors"
	"strings"
	"testing"

	"github.com/0x404Arch/lyro/internal/domain"
)

func TestBuildQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		song       domain.Song
		wantQuery  string
		wantTitle  string
		wantArtist string
	}{
		{
			name:       "title and artist",
			song:       domain.Song{Title: "  Song Name  ", Artist: "  Artist Name  "},
			wantQuery:  "Song Name Artist Name",
			wantTitle:  "Song Name",
			wantArtist: "Artist Name",
		},
		{
			name:      "title only",
			song:      domain.Song{Title: "Song Name"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "channel is never the artist",
			song:      domain.Song{Title: "Song Name", Channel: "Artist - Topic"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:       "official video bracket",
			song:       domain.Song{Title: "Song Name (Official Video)", Artist: "Artist"},
			wantQuery:  "Song Name Artist",
			wantTitle:  "Song Name",
			wantArtist: "Artist",
		},
		{
			name:      "official music video square bracket",
			song:      domain.Song{Title: "Song Name [Official Music Video]"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "m slash v bracket",
			song:      domain.Song{Title: "Song Name (M/V)"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "trailing official video after separator",
			song:      domain.Song{Title: "Song Name - Official Video"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "trailing lyrics after separator",
			song:      domain.Song{Title: "Song Name | Lyrics"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "live is preserved",
			song:      domain.Song{Title: "Song Name (Live)"},
			wantQuery: "Song Name (Live)",
			wantTitle: "Song Name (Live)",
		},
		{
			name:      "remix is preserved",
			song:      domain.Song{Title: "Song Name - Remix"},
			wantQuery: "Song Name - Remix",
			wantTitle: "Song Name - Remix",
		},
		{
			name:      "featured credit is removed from the query",
			song:      domain.Song{Title: "Song Name (feat. Other Artist)"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:       "unbracketed featured credit is removed from the query",
			song:       domain.Song{Title: "Song Name ft. Other Artist", Artist: "Artist"},
			wantQuery:  "Song Name Artist",
			wantTitle:  "Song Name",
			wantArtist: "Artist",
		},
		{
			name:      "noise bracket in middle is removed",
			song:      domain.Song{Title: "Song Name (Official Video) Remix"},
			wantQuery: "Song Name Remix",
			wantTitle: "Song Name Remix",
		},
		{
			name:      "multiple noise forms",
			song:      domain.Song{Title: "Song Name (Lyrics) - Official Audio"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "empty bracket falls back to original title",
			song:      domain.Song{Title: "(Official Video)"},
			wantQuery: "(Official Video)",
			wantTitle: "(Official Video)",
		},
		{
			name:      "remaster bracket is packaging",
			song:      domain.Song{Title: "Song Name (Official Video) (4K Remaster)"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "composed packaging bracket",
			song:      domain.Song{Title: "Song Name (Official Video Remastered)"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:      "release year bracket",
			song:      domain.Song{Title: "Song Name (Remastered 2011)"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
		{
			name:       "en dash artist credit named by the channel",
			song:       domain.Song{Title: "Artist – Song Name (Official Video)", Channel: "Artist"},
			wantQuery:  "Song Name Artist",
			wantTitle:  "Song Name",
			wantArtist: "Artist",
		},
		{
			name:       "artist credit survives channel packaging",
			song:       domain.Song{Title: "Artist - Song Name", Channel: "ArtistVEVO"},
			wantQuery:  "Song Name Artist",
			wantTitle:  "Song Name",
			wantArtist: "Artist",
		},
		{
			name:       "artist credit survives an official channel suffix",
			song:       domain.Song{Title: "Artist - Song Name", Channel: "Artist Official"},
			wantQuery:  "Song Name Artist",
			wantTitle:  "Song Name",
			wantArtist: "Artist",
		},
		{
			name:      "artist credit is not split without a matching channel",
			song:      domain.Song{Title: "Artist - Song Name", Channel: "Some Channel"},
			wantQuery: "Artist - Song Name",
			wantTitle: "Artist - Song Name",
		},
		{
			name:       "artist metadata is never overwritten",
			song:       domain.Song{Title: "Artist - Song Name", Artist: "Other Artist", Channel: "Artist"},
			wantQuery:  "Artist - Song Name Other Artist",
			wantTitle:  "Artist - Song Name",
			wantArtist: "Other Artist",
		},
		{
			name:      "packaging remainder never becomes a title",
			song:      domain.Song{Title: "Song Name - Official Video", Channel: "Song Name"},
			wantQuery: "Song Name",
			wantTitle: "Song Name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			q, err := buildQuery(tt.song)
			if err != nil {
				t.Fatalf("buildQuery() unexpected error: %v", err)
			}
			if got := q.string(); got != tt.wantQuery {
				t.Errorf("query.string() = %q, want %q", got, tt.wantQuery)
			}
			if q.title != tt.wantTitle {
				t.Errorf("query.title = %q, want %q", q.title, tt.wantTitle)
			}
			if q.artist != tt.wantArtist {
				t.Errorf("query.artist = %q, want %q", q.artist, tt.wantArtist)
			}
		})
	}
}

func TestBuildFallbackQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		song      domain.Song
		wantQuery string
		wantOK    bool
	}{
		{
			name:      "keeps only the leading segment",
			song:      domain.Song{Title: "Artist - Song Name (From the Motion Picture)", Channel: "Artist"},
			wantQuery: "Song Name Artist",
			wantOK:    true,
		},
		{
			name:      "drops every bracketed group",
			song:      domain.Song{Title: "Song Name (From the Motion Picture)"},
			wantQuery: "Song Name",
			wantOK:    true,
		},
		{
			name:      "keeps the song when the artist credit is unconfirmed",
			song:      domain.Song{Title: "Artist - Song Name (From the Motion Picture)", Channel: "Other"},
			wantQuery: "Song Name",
			wantOK:    true,
		},
		{
			name:   "already minimal title adds nothing",
			song:   domain.Song{Title: "Song Name"},
			wantOK: false,
		},
		{
			name:   "packaging only title adds nothing",
			song:   domain.Song{Title: "(Official Video)"},
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			primary, err := buildQuery(tt.song)
			if err != nil {
				t.Fatalf("buildQuery() unexpected error: %v", err)
			}

			fallback, ok := buildFallbackQuery(tt.song, primary)
			if ok != tt.wantOK {
				t.Fatalf("buildFallbackQuery() ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got := fallback.string(); got != tt.wantQuery {
				t.Fatalf("fallback.string() = %q, want %q", got, tt.wantQuery)
			}
		})
	}
}

func TestBuildQueryRejectsBlankTitle(t *testing.T) {
	t.Parallel()

	tests := []string{"", "   ", "\n\t"}

	for _, title := range tests {
		title := title
		t.Run("blank", func(t *testing.T) {
			t.Parallel()

			_, err := buildQuery(domain.Song{Title: title, Artist: "Artist"})
			if !errors.Is(err, ErrEmptyQuery) {
				t.Fatalf("buildQuery() error = %v, want errors.Is(..., ErrEmptyQuery)", err)
			}
		})
	}
}

func TestBuildQueryBoundsLength(t *testing.T) {
	t.Parallel()

	q, err := buildQuery(domain.Song{
		Title:  strings.Repeat("a", 400),
		Artist: strings.Repeat("b", 50),
	})
	if err != nil {
		t.Fatalf("buildQuery() unexpected error: %v", err)
	}

	if got := len([]rune(q.string())); got != maxQueryRunes {
		t.Fatalf("query length = %d runes, want %d", got, maxQueryRunes)
	}
}

func TestCleanTitlePreservesUnicode(t *testing.T) {
	t.Parallel()

	const title = "Été (Official Video)"

	if got := cleanTitle(title); got != "Été" {
		t.Fatalf("cleanTitle() = %q, want %q", got, "Été")
	}
}

func TestExtractVersionFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		title string
		want  versionFlags
	}{
		{name: "plain title", title: "Song Name", want: 0},
		{name: "live forever is a title", title: "Live Forever", want: 0},
		{name: "cover me is a title", title: "Cover Me", want: 0},
		{name: "acoustic in a title", title: "Acoustic #3", want: 0},
		{name: "bracketed live", title: "Song Name (Live)", want: versionLive},
		{name: "separated live", title: "Song Name - Live", want: versionLive},
		{name: "live at venue", title: "Song Name - Live at Wembley", want: versionLive},
		{name: "bracketed acoustic", title: "Song Name (Acoustic)", want: versionAcoustic},
		{name: "bracketed unplugged", title: "Song Name (Unplugged)", want: versionUnplugged},
		{name: "bracketed remix", title: "Song Name (Remix)", want: versionRemix},
		{name: "unbracketed remix", title: "Song Name Remix", want: versionRemix},
		{name: "bracketed cover", title: "Song Name (Cover)", want: versionCover},
		{name: "bracketed instrumental", title: "Song Name (Instrumental)", want: versionInstrumental},
		{name: "bracketed karaoke", title: "Song Name (Karaoke)", want: versionKaraoke},
		{name: "bracketed demo", title: "Song Name (Demo)", want: versionDemo},
		{name: "separated sped up", title: "Song Name - Sped Up", want: versionSpedUp},
		{name: "bracketed slowed down", title: "Song Name (Slowed Down)", want: versionSlowed},
		{name: "bracketed nightcore", title: "Song Name (Nightcore)", want: versionNightcore},
		{name: "bracketed 8d", title: "Song Name (8D Audio)", want: versionEightD},
		{name: "bracketed extended mix", title: "Song Name (Extended Mix)", want: versionExtended},
		{name: "bracketed radio edit", title: "Song Name (Radio Edit)", want: versionRadioEdit},
		{name: "bracketed edit", title: "Song Name (Edit)", want: versionEdit},
		{name: "bracketed reverb", title: "Song Name (Reverb)", want: versionReverb},
		{name: "remastered is ignored", title: "Song Name (Remastered)", want: 0},
		{name: "noise is not a version", title: "Song Name (Official Video)", want: 0},
		{name: "multiple versions", title: "Song Name (Remix) (Live)", want: versionRemix | versionLive},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := extractVersionFlags(tt.title); got != tt.want {
				t.Fatalf("extractVersionFlags(%q) = %b, want %b", tt.title, got, tt.want)
			}
		})
	}
}
