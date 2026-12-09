// Package update compares the running build with the latest GitHub release.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Repository is the GitHub repository that publishes releases for this program.
	Repository = "ohmykreee/live-rechat"
	// ReleasePage always resolves to the newest release, so the console can link
	// to it without knowing the version tag.
	ReleasePage = "https://github.com/" + Repository + "/releases/latest"

	latestReleaseAPI = "https://api.github.com/repos/" + Repository + "/releases/latest"
)

// State is the outcome of a release check.
type State string

const (
	// StateUpToDate means the running build is the newest release.
	StateUpToDate State = "up_to_date"
	// StateAvailable means a newer release exists.
	StateAvailable State = "available"
	// StateFailed means the release could not be read or compared.
	StateFailed State = "failed"
)

// Status describes the newest known release and how it compares with this build.
type Status struct {
	State      State     `json:"state"`
	Current    string    `json:"current"`
	Latest     string    `json:"latest"`
	ReleaseURL string    `json:"release_url"`
	CheckedAt  time.Time `json:"checked_at"`
	Error      string    `json:"error,omitempty"`
}

// Checker reads the latest release from GitHub. Tests replace the client,
// URLs, and release page with an httptest server or another repository.
type Checker struct {
	Client *http.Client
	APIURL string
	// LatestPageURL is the releases page that redirects to the newest tag. It is
	// read when the API declines the request, because the unauthenticated API
	// quota is spent per address. Empty uses ReleasePage.
	LatestPageURL string
	// ReleaseURL is the download page reported in Status. Empty uses ReleasePage.
	ReleaseURL string
}

// NewChecker returns a checker with a bounded request timeout.
func NewChecker() *Checker {
	return &Checker{
		Client:        &http.Client{Timeout: 8 * time.Second},
		APIURL:        latestReleaseAPI,
		LatestPageURL: ReleasePage,
		ReleaseURL:    ReleasePage,
	}
}

// Check fetches the latest release tag and compares it with current. The build
// channel is not part of the comparison: nightly v1.0.0 and release v1.0.0 are
// the same version, so only a higher release version asks for an update.
func (c *Checker) Check(ctx context.Context, current string) Status {
	releaseURL := c.ReleaseURL
	if releaseURL == "" {
		releaseURL = ReleasePage
	}
	status := Status{
		Current:    normalize(current),
		ReleaseURL: releaseURL,
		CheckedAt:  time.Now().UTC(),
	}
	tag, err := c.latestTag(ctx)
	if err != nil {
		status.State = StateFailed
		status.Error = err.Error()
		return status
	}
	status.Latest = normalize(tag)
	remote, ok := parse(status.Latest)
	if !ok {
		status.State = StateFailed
		status.Error = fmt.Sprintf("unexpected release tag %q", tag)
		return status
	}
	local, ok := parse(status.Current)
	if !ok {
		local = version{}
	}
	if compare(remote, local) > 0 {
		status.State = StateAvailable
		return status
	}
	status.State = StateUpToDate
	return status
}

func (c *Checker) latestTag(ctx context.Context) (string, error) {
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	apiURL := c.APIURL
	if apiURL == "" {
		apiURL = latestReleaseAPI
	}
	tag, err := latestTagFromAPI(ctx, client, apiURL)
	if err == nil {
		return tag, nil
	}
	var declined *declinedError
	if !errors.As(err, &declined) {
		return "", err
	}
	// The API answers 403 or 429 once the unauthenticated quota for this address
	// is spent. The releases page redirects to the newest tag without that quota.
	pageURL := c.LatestPageURL
	if pageURL == "" {
		pageURL = ReleasePage
	}
	tag, pageErr := latestTagFromPage(ctx, client, pageURL)
	if pageErr != nil {
		// The page request is now the step that stopped the check, so its failure
		// is what the console reports.
		return "", pageErr
	}
	return tag, nil
}

func latestTagFromAPI(ctx context.Context, client *http.Client, apiURL string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("release request failed: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "live-rechat")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("release request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests {
			return "", &declinedError{status: response.StatusCode}
		}
		return "", fmt.Errorf("release request returned status %d", response.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&payload); err != nil {
		return "", fmt.Errorf("release response is not readable: %w", err)
	}
	return readableTag(payload.TagName)
}

// latestTagFromPage reads the tag from the redirect target of the releases page.
// Only HEAD is sent and the redirect is not followed, so no page body is read.
func latestTagFromPage(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, pageURL, nil)
	if err != nil {
		return "", fmt.Errorf("release page request failed: %w", err)
	}
	request.Header.Set("User-Agent", "live-rechat")
	// Copy the client instead of changing it: the caller's client keeps following
	// redirects for the API request.
	stopAtRedirect := *client
	stopAtRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := stopAtRedirect.Do(request)
	if err != nil {
		return "", fmt.Errorf("release page request failed: %w", err)
	}
	defer response.Body.Close()
	location := ""
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		location = strings.TrimSpace(response.Header.Get("Location"))
	}
	if location == "" {
		return "", fmt.Errorf("release page request returned status %d", response.StatusCode)
	}
	target, err := url.Parse(location)
	if err != nil {
		return "", fmt.Errorf("release page redirect is not readable: %w", err)
	}
	const tagMarker = "/releases/tag/"
	index := strings.LastIndex(target.Path, tagMarker)
	if index < 0 {
		return "", fmt.Errorf("release page redirect points to %q", target.Path)
	}
	return readableTag(target.Path[index+len(tagMarker):])
}

// readableTag returns the tag or explains why it cannot be compared.
func readableTag(raw string) (string, error) {
	tag := strings.TrimSpace(raw)
	if tag == "" {
		return "", errors.New("release response has no tag")
	}
	return tag, nil
}

// declinedError reports an API response that refuses the request because the
// caller's unauthenticated quota is spent.
type declinedError struct {
	status int
}

func (e *declinedError) Error() string {
	return fmt.Sprintf("release request returned status %d", e.status)
}

// normalize returns the version without a leading v and without build metadata.
func normalize(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > 0 && (raw[0] == 'v' || raw[0] == 'V') {
		raw = raw[1:]
	}
	if index := strings.IndexByte(raw, '+'); index >= 0 {
		raw = raw[:index]
	}
	return raw
}

// version is a semantic version: numeric core parts plus optional pre-release
// identifiers. Build metadata is ignored.
type version struct {
	core []int
	pre  []string
}

func parse(raw string) (version, bool) {
	raw = normalize(raw)
	core := raw
	var pre []string
	if index := strings.IndexByte(raw, '-'); index >= 0 {
		core = raw[:index]
		pre = strings.Split(raw[index+1:], ".")
	}
	if core == "" {
		return version{}, false
	}
	parts := strings.Split(core, ".")
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return version{}, false
		}
		numbers = append(numbers, number)
	}
	return version{core: numbers, pre: pre}, true
}

// compare returns -1 when a is older than b, 0 when they are equal, and 1 when
// a is newer. Missing core parts count as zero, and a pre-release is older than
// the matching final version.
func compare(a, b version) int {
	length := len(a.core)
	if len(b.core) > length {
		length = len(b.core)
	}
	for index := 0; index < length; index++ {
		left, right := part(a.core, index), part(b.core, index)
		if left != right {
			if left < right {
				return -1
			}
			return 1
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		switch {
		case len(a.pre) == 0 && len(b.pre) == 0:
			return 0
		case len(a.pre) == 0:
			return 1
		default:
			return -1
		}
	}
	length = len(a.pre)
	if len(b.pre) > length {
		length = len(b.pre)
	}
	for index := 0; index < length; index++ {
		if index >= len(a.pre) {
			return -1
		}
		if index >= len(b.pre) {
			return 1
		}
		if result := compareIdentifier(a.pre[index], b.pre[index]); result != 0 {
			return result
		}
	}
	return 0
}

func part(numbers []int, index int) int {
	if index >= len(numbers) {
		return 0
	}
	return numbers[index]
}

func compareIdentifier(a, b string) int {
	left, leftErr := strconv.Atoi(a)
	right, rightErr := strconv.Atoi(b)
	switch {
	case leftErr == nil && rightErr == nil:
		switch {
		case left < right:
			return -1
		case left > right:
			return 1
		default:
			return 0
		}
	case leftErr == nil:
		// Numeric identifiers always have lower precedence than alphanumeric ones.
		return -1
	case rightErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
