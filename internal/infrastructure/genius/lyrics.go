package genius

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	// defaultLyricsBaseURL is the public Genius song page origin. The search
	// API returns absolute page URLs on this origin.
	defaultLyricsBaseURL = "https://genius.com"

	// defaultLyricsTimeout bounds one song page request when the caller does
	// not supply an HTTP client.
	defaultLyricsTimeout = 15 * time.Second

	// maxLyricsPageBytes bounds how much of a song page is buffered. Genius
	// song pages are large, but the lyrics themselves are a small fraction.
	maxLyricsPageBytes = 4 << 20 // 4 MiB

	// lyricsUserAgent identifies Lyro to Genius. Genius serves an HTML page
	// without it but may reject the default Go user agent.
	lyricsUserAgent = "Lyro/0.1 (+https://github.com/0x404Arch/Lyro)"

	// lyricsSource is recorded on every successfully retrieved Lyrics value.
	lyricsSource = "genius"
)

var (
	// ErrLyricsUnavailable indicates that the matched Genius page did not
	// contain a lyrics body.
	ErrLyricsUnavailable = errors.New("genius lyrics unavailable")

	// ErrLyricsRequestFailed indicates that the song page could not be
	// fetched, including transport failures and provider-side server errors.
	ErrLyricsRequestFailed = errors.New("genius lyrics request failed")

	// ErrLyricsRateLimited indicates that Genius rejected the page request
	// because of rate limiting.
	ErrLyricsRateLimited = errors.New("genius lyrics rate limited")

	// ErrLyricsUnauthorized indicates that Genius refused the page request.
	ErrLyricsUnauthorized = errors.New("genius lyrics unauthorized")

	// ErrLyricsInvalidResponse indicates that the response could not be
	// trusted as a Genius song page.
	ErrLyricsInvalidResponse = errors.New("invalid genius lyrics response")
)

// LyricsProvider implements application.LyricsProvider by matching a song on
// Genius and retrieving the lyrics text from the matched song page.
//
// The Genius JSON API returns search metadata only, so the provider composes
// Search and Match, then fetches the matched page and extracts the lyrics
// containers. The page request never carries the Genius API token: it is a
// different origin and does not need it.
type LyricsProvider struct {
	search     *Client
	pageClient *http.Client
	baseURL    string
}

var _ application.LyricsProvider = (*LyricsProvider)(nil)

// NewLyricsProvider constructs a lyrics provider from a configured search
// client. A nil pageClient is replaced by an http.Client with a 15-second
// timeout.
func NewLyricsProvider(search *Client, pageClient *http.Client) (*LyricsProvider, error) {
	if search == nil {
		return nil, errors.New("new genius lyrics provider: search client is required")
	}
	if pageClient == nil {
		pageClient = &http.Client{Timeout: defaultLyricsTimeout}
	}

	return &LyricsProvider{
		search:     search,
		pageClient: pageClient,
		baseURL:    defaultLyricsBaseURL,
	}, nil
}

// Lyrics searches Genius for song, selects the single confident match and
// returns the lyrics from that song's page.
//
// It returns an error wrapping domain.ErrSongNotFound when no Genius song is
// plausible, domain.ErrLyricsNotFound when the matched page has no lyrics, and
// domain.ErrAmbiguousSongMatch when multiple songs are equally plausible.
// Errors never include the access token, the song page URL or the page body.
func (p *LyricsProvider) Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error) {
	candidates, err := p.search.Search(ctx, song)
	if err != nil {
		return domain.Lyrics{}, fmt.Errorf("genius lyrics: search: %w", err)
	}

	candidate, err := Match(song, candidates)
	if err != nil {
		return domain.Lyrics{}, fmt.Errorf("genius lyrics: match: %w", err)
	}

	text, err := p.fetchLyrics(ctx, candidate.URL)
	if err != nil {
		return domain.Lyrics{}, fmt.Errorf("genius lyrics: %w", err)
	}
	if strings.TrimSpace(text) == "" {
		return domain.Lyrics{}, fmt.Errorf(
			"genius lyrics: %w: %w",
			ErrLyricsUnavailable, domain.ErrLyricsNotFound,
		)
	}

	return domain.Lyrics{Text: text, Source: lyricsSource}, nil
}

// fetchLyrics validates the matched song page URL, fetches it and extracts the
// lyrics text.
func (p *LyricsProvider) fetchLyrics(ctx context.Context, rawURL string) (string, error) {
	endpoint, err := p.songPageURL(rawURL)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("song page: build request: %w", ErrLyricsRequestFailed)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", lyricsUserAgent)

	resp, err := p.pageClient.Do(req)
	if err != nil {
		return "", lyricsTransportError(err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return "", lyricsStatusError(resp.StatusCode)
	}

	body, err := readLyricsPage(resp.Body)
	if err != nil {
		return "", err
	}

	return extractLyrics(body)
}

// songPageURL accepts only an absolute HTTPS URL on the configured Genius
// origin. This keeps a compromised search response from turning the page
// fetcher into an arbitrary-host client.
func (p *LyricsProvider) songPageURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("song page: empty url: %w", ErrLyricsInvalidResponse)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("song page: parse url: %w", ErrLyricsInvalidResponse)
	}
	if parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("song page: unsupported url: %w", ErrLyricsInvalidResponse)
	}

	base, err := url.Parse(p.baseURL)
	if err != nil {
		return "", fmt.Errorf("song page: invalid base url: %w", ErrLyricsInvalidResponse)
	}
	if !strings.EqualFold(parsed.Scheme, base.Scheme) || !strings.EqualFold(parsed.Host, base.Host) {
		return "", fmt.Errorf("song page: unexpected host: %w", ErrLyricsInvalidResponse)
	}

	return parsed.String(), nil
}

// readLyricsPage bounds and reads a song page body.
func readLyricsPage(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxLyricsPageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("song page: read response: %w", ErrLyricsRequestFailed)
	}
	if len(data) > maxLyricsPageBytes {
		return nil, fmt.Errorf(
			"song page: response exceeds %d bytes: %w",
			maxLyricsPageBytes, ErrLyricsInvalidResponse,
		)
	}

	return data, nil
}

// lyricsTransportError wraps a transport failure while dropping the request URL
// from the reported message.
func lyricsTransportError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return fmt.Errorf("song page: %w: %w", ErrLyricsRequestFailed, urlErr.Err)
	}

	return fmt.Errorf("song page: %w: %w", ErrLyricsRequestFailed, err)
}

// lyricsStatusError classifies a non-2xx song page response. The response body
// is never echoed in the returned error.
func lyricsStatusError(status int) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("song page: %w", ErrLyricsUnauthorized)
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("song page: %w", ErrLyricsRateLimited)
	case status >= http.StatusInternalServerError:
		return fmt.Errorf("song page: status %d: %w", status, ErrLyricsRequestFailed)
	default:
		return fmt.Errorf("song page: unexpected status %d: %w", status, ErrLyricsRequestFailed)
	}
}

// extractLyrics returns the plain-text lyrics embedded in a Genius song page.
//
// Genius renders lyrics into one or more div[data-lyrics-container="true"]
// elements, using <br> for line breaks and data-exclude-from-selection subtrees
// for chrome such as the contributor header. A page without a lyrics container
// yields an empty string so the caller can report unavailable lyrics.
func extractLyrics(page []byte) (string, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return "", fmt.Errorf("song page: parse html: %w", ErrLyricsInvalidResponse)
	}

	containers := findLyricsContainers(doc, false)
	if len(containers) == 0 {
		// Older pages omit the data attribute but keep the styling class.
		containers = findLyricsContainers(doc, true)
	}

	var combined strings.Builder
	for _, container := range containers {
		var rendered strings.Builder
		renderLyricsNode(&rendered, container)

		text := normalizeLyrics(rendered.String())
		if text == "" {
			continue
		}
		if combined.Len() > 0 {
			combined.WriteString("\n\n")
		}
		combined.WriteString(text)
	}

	return combined.String(), nil
}

// findLyricsContainers returns the outermost lyrics containers in document
// order. When byClass is false it matches data-lyrics-container="true";
// otherwise it matches the Lyrics__Container styling class.
func findLyricsContainers(node *html.Node, byClass bool) []*html.Node {
	var found []*html.Node
	collectLyricsContainers(node, byClass, &found)

	return found
}

func collectLyricsContainers(node *html.Node, byClass bool, found *[]*html.Node) {
	if isLyricsContainer(node, byClass) {
		*found = append(*found, node)
		return
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		collectLyricsContainers(child, byClass, found)
	}
}

func isLyricsContainer(node *html.Node, byClass bool) bool {
	if node.Type != html.ElementNode || node.Data != "div" {
		return false
	}
	if byClass {
		return strings.Contains(attrValue(node, "class"), "Lyrics__Container")
	}

	return hasAttr(node, "data-lyrics-container", "true")
}

// renderLyricsNode writes the readable text of node. Line breaks are preserved,
// block boundaries become single newlines and UI chrome is skipped.
func renderLyricsNode(b *strings.Builder, node *html.Node) {
	if node.Type == html.TextNode {
		writeTextNode(b, node.Data)
		return
	}
	if node.Type != html.ElementNode {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderLyricsNode(b, child)
		}
		return
	}
	if isLyricsChrome(node) || isSkippedElement(node.Data) {
		return
	}
	if node.Data == "br" {
		// Unlike a block boundary, <br> must always advance a line so that
		// consecutive breaks keep the blank lines between song sections.
		writeLineBreak(b)
		return
	}

	block := isBlockElement(node.Data)
	if block {
		ensureNewline(b)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		renderLyricsNode(b, child)
	}
	if block {
		ensureNewline(b)
	}
}

// writeTextNode writes an HTML text node, collapsing runs of whitespace into a
// single space so that source indentation never reaches the output. A leading
// space is dropped at the start of a line; a trailing space is kept so that
// adjacent inline elements remain separated, then trimmed when the line ends.
func writeTextNode(b *strings.Builder, data string) {
	text := collapseWhitespace(data)
	if text == "" {
		return
	}
	if atLineStart(b) {
		text = strings.TrimLeft(text, " ")
	}
	if text != "" {
		b.WriteString(text)
	}
}

// collapseWhitespace replaces every run of Unicode whitespace with a single
// space, preserving a leading and trailing space when the source had one.
func collapseWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	pendingSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			pendingSpace = true
			continue
		}
		if pendingSpace {
			b.WriteByte(' ')
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	if pendingSpace {
		b.WriteByte(' ')
	}

	return b.String()
}

// writeLineBreak ends the current line, dropping any trailing space first.
func writeLineBreak(b *strings.Builder) {
	trimTrailingSpaces(b)
	b.WriteByte('\n')
}

// atLineStart reports whether the buffer is empty or ends with a newline.
func atLineStart(b *strings.Builder) bool {
	return b.Len() == 0 || strings.HasSuffix(b.String(), "\n")
}

// trimTrailingSpaces removes spaces already written at the end of the buffer.
func trimTrailingSpaces(b *strings.Builder) {
	text := b.String()
	trimmed := strings.TrimRight(text, " ")
	if len(trimmed) == len(text) {
		return
	}
	b.Reset()
	b.WriteString(trimmed)
}

// isLyricsChrome reports whether node holds Genius interface text rather than
// lyrics. Genius normally marks these subtrees explicitly.
func isLyricsChrome(node *html.Node) bool {
	if hasAttr(node, "data-exclude-from-selection", "true") {
		return true
	}

	return strings.Contains(attrValue(node, "class"), "LyricsHeader__Container")
}

func isSkippedElement(name string) bool {
	switch name {
	case "script", "style", "noscript", "template", "svg":
		return true
	default:
		return false
	}
}

func isBlockElement(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "dd", "div", "dl", "dt",
		"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3",
		"h4", "h5", "h6", "header", "hr", "li", "main", "nav", "ol", "p", "pre",
		"section", "table", "tbody", "td", "tfoot", "th", "thead", "tr", "ul":
		return true
	default:
		return false
	}
}

// ensureNewline advances to a new line unless the buffer is empty or already
// at the start of one.
func ensureNewline(b *strings.Builder) {
	if b.Len() == 0 || atLineStart(b) {
		return
	}
	trimTrailingSpaces(b)
	b.WriteByte('\n')
}

// normalizeLyrics trims trailing spaces, collapses runs of blank lines and
// strips leading and trailing whitespace.
func normalizeLyrics(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\u00a0", " ")

	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			if len(cleaned) == 0 || cleaned[len(cleaned)-1] == "" {
				continue
			}
		}
		cleaned = append(cleaned, line)
	}

	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func hasAttr(node *html.Node, key, value string) bool {
	for _, attr := range node.Attr {
		if attr.Key == key && strings.EqualFold(attr.Val, value) {
			return true
		}
	}

	return false
}

func attrValue(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}

	return ""
}
