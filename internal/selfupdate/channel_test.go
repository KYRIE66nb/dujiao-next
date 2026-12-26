package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestCustomInstallPinsVersionAndRejectsRollback(t *testing.T) {
	dir, err := os.MkdirTemp("", "dj-update-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "latest.json"), []byte(`{"version":"v1.6.2+custom.3"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"2", "4"}, {"3", "3"}, {"4", "3"}} {
		_, err := RequestInstall(context.Background(), dir, "v1.6.2+custom."+pair[0], "v1.6.2+custom."+pair[1])
		if !errors.Is(err, ErrNoUpdateAvailable) {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "install.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var req map[string]string
		if json.NewDecoder(conn).Decode(&req) != nil || len(req) != 2 || req["current"] != "v1.6.2+custom.2" || req["target"] != "v1.6.2+custom.3" {
			return
		}
		_ = json.NewEncoder(conn).Encode(State{Status: StatusRunning, TargetVersion: req["target"]})
	}()
	state, err := RequestInstall(context.Background(), dir, "v1.6.2+custom.2", "v1.6.2+custom.3")
	if err != nil || state.Status != StatusRunning {
		t.Fatalf("%+v: %v", state, err)
	}
}
