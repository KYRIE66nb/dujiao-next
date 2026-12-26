package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/dujiao-next/internal/version"
)

func ChannelState(directory string) (State, error) {
	var state State
	data, err := os.ReadFile(filepath.Join(directory, "status.json"))
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func ChannelAvailable(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, "install.sock"))
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func RequestInstall(ctx context.Context, directory, current, target string) (State, error) {
	var state State
	release, err := version.CheckCustomRelease(directory, current)
	if err != nil {
		return state, err
	}
	if !release.HasUpdate || release.LatestVersion != target {
		return state, ErrNoUpdateAvailable
	}
	conn, err := new(net.Dialer).DialContext(ctx, "unix", filepath.Join(directory, "install.sock"))
	if err != nil {
		return state, err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return state, err
	}
	if err = json.NewEncoder(conn).Encode(map[string]string{"current": current, "target": target}); err != nil {
		return state, err
	}
	if err = json.NewDecoder(conn).Decode(&state); err != nil {
		return state, err
	}
	if state.Error == "busy" {
		return State{}, ErrUpdateInProgress
	}
	if state.Status != StatusRunning || state.TargetVersion != target {
		return State{}, errors.New("custom release rejected")
	}
	return state, nil
}
