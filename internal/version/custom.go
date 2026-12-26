package version

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const CustomChannelDir = "/run/dujiao-channel"

var customVersion = regexp.MustCompile(`^v([0-9]+\.[0-9]+\.[0-9]+)\+custom\.([1-9][0-9]*)$`)

func IsNewerCustomVersion(latest, current string) (bool, error) {
	next, installed := customVersion.FindStringSubmatch(latest), customVersion.FindStringSubmatch(current)
	if next == nil || installed == nil {
		return false, errors.New("invalid custom version")
	}
	if next[1] != installed[1] {
		return IsNewerVersion(next[1], installed[1])
	}
	if _, err := parseSemver(next[1]); err != nil {
		return false, err
	}
	return compareNumericIdentifiers(next[2], installed[2]) > 0, nil
}

func CheckCustomRelease(directory, current string) (*CheckResult, error) {
	data, err := os.ReadFile(filepath.Join(directory, "latest.json"))
	if err != nil {
		return nil, err
	}
	var release struct {
		Version     string    `json:"version"`
		PublishedAt time.Time `json:"published_at"`
		Notes       string    `json:"notes"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, err
	}
	newer, err := IsNewerCustomVersion(release.Version, current)
	if err != nil {
		return nil, err
	}
	return &CheckResult{
		Channel: "custom", Source: "varrge/dujiao-next",
		CurrentVersion: current, LatestVersion: release.Version, HasUpdate: newer,
		PublishedAt: &release.PublishedAt, ReleaseNotes: release.Notes,
	}, nil
}
