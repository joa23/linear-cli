// Package update tells the user, at most once a day, that a newer version of
// the CLI is available. It never fails and never delays a command for long.
package update

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/joa23/linear-cli/internal/fileutil"
)

const (
	latestReleaseURL = "https://api.github.com/repos/joa23/linear-cli/releases/latest"
	checkInterval    = 24 * time.Hour
	maxWait          = time.Second
)

// Checker looks for a newer release
type Checker struct {
	Current   string // version of this program
	URL       string // where to read the latest release
	StatePath string // file that remembers the last check
	Disabled  bool
	Now       func() time.Time
}

// NewChecker creates a checker for the installed version. The check is off in
// CI and when LINEAR_NO_UPDATE_CHECK is set.
func NewChecker(current string) *Checker {
	home, err := os.UserHomeDir()
	return &Checker{
		Current:   current,
		URL:       latestReleaseURL,
		StatePath: filepath.Join(home, ".config", "linear", "update-check.json"),
		Disabled:  err != nil || os.Getenv("CI") != "" || os.Getenv("LINEAR_NO_UPDATE_CHECK") != "",
		Now:       time.Now,
	}
}

// Notice returns a message if a newer version exists and no check ran in the
// last day. In all other cases, including errors, it returns "".
func (c *Checker) Notice() string {
	current, ok := parseVersion(c.Current)
	if c.Disabled || !ok || c.checkedRecently() {
		return ""
	}
	// Save first: a failed check also waits a day, and parallel commands stay quiet
	if c.saveCheck(c.Now()) != nil {
		return ""
	}
	latest, ok := c.fetchLatest()
	if !ok || !latest.newerThan(current) {
		return ""
	}
	return fmt.Sprintf("A new version of linear is available: %s → %s\nUpdate: brew upgrade linear-cli", current, latest)
}

type state struct {
	CheckedAt time.Time `json:"checked_at"`
}

func (c *Checker) checkedRecently() bool {
	data, err := os.ReadFile(c.StatePath)
	if err != nil {
		return false
	}
	var last state
	if json.Unmarshal(data, &last) != nil {
		return false
	}
	age := c.Now().Sub(last.CheckedAt)
	return age >= 0 && age < checkInterval
}

func (c *Checker) saveCheck(at time.Time) error {
	data, err := json.Marshal(state{CheckedAt: at})
	if err != nil {
		return err
	}
	return fileutil.WritePrivate(c.StatePath, data)
}

func (c *Checker) fetchLatest() (version, bool) {
	client := &http.Client{Timeout: maxWait}
	resp, err := client.Get(c.URL)
	if err != nil {
		return version{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return version{}, false
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if json.NewDecoder(resp.Body).Decode(&release) != nil {
		return version{}, false
	}
	return parseVersion(release.TagName)
}

// version is a released version: major, minor, patch
type version [3]int

var versionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// parseVersion accepts only released versions, so local builds never match
func parseVersion(text string) (version, bool) {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return version{}, false
	}
	var v version
	for i := range v {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return version{}, false
		}
		v[i] = n
	}
	return v, true
}

func (v version) newerThan(other version) bool {
	for i := range v {
		if v[i] != other[i] {
			return v[i] > other[i]
		}
	}
	return false
}

func (v version) String() string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}
