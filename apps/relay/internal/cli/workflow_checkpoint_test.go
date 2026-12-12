package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/qiniu/go-sdk/v7/storage"
)

func TestUploadCheckpointSurvivesSDKFinalizationDeletion(t *testing.T) {
	state := t.TempDir()
	file := uploadFile{Path: "file.bin", Size: 8 << 20}
	payload := filepath.Join(state, "payload", file.Path)
	os.MkdirAll(filepath.Dir(payload), 0700)
	f, err := os.Create(payload)
	if err != nil {
		t.Fatal(err)
	}
	f.Truncate(file.Size)
	f.Close()
	info, _ := os.Stat(payload)
	cfg := workflowConfig{AccessKey: "test-ak", Bucket: "test-bucket"}
	key := (&storage.FileRecorder{}).GenerateRecorderKey([]string{cfg.AccessKey, cfg.Bucket, "files/" + file.Path, "v2", payload, strconv.Itoa(4 << 20)}, info)
	path := filepath.Join(state, "users", "xfer-upload", "rput", cfg.Bucket, "v2", key)
	os.MkdirAll(filepath.Dir(path), 0700)
	data, _ := json.Marshal(map[string]any{
		"v": "1.0.0", "s": file.Size, "m": info.ModTime().UnixNano(), "e": time.Now().Add(time.Hour).Unix(), "i": "test-session",
		"c": []map[string]any{{"o": 0, "s": 4 << 20, "e": "confirmed-etag", "p": 1}},
	})
	os.WriteFile(path, data, 0600)
	checkpoint := uploadCheckpoint{state: state, cfg: cfg, prefix: "files/", file: file}
	checkpoint.retain()
	os.Remove(path)
	checkpoint.restore()
	if got := confirmedUploadBytes(state, cfg, "files/", file); got != 4<<20 {
		t.Fatalf("confirmed parts lost before object confirmation: %d", got)
	}
	// A damaged write cannot destroy the previously retained valid checkpoint.
	os.WriteFile(path, []byte("{"), 0600)
	checkpoint.retain()
	checkpoint.restore()
	if got := confirmedUploadBytes(state, cfg, "files/", file); got != 4<<20 {
		t.Fatalf("truncated SDK write destroyed the backup: %d", got)
	}
	if !invalidUploadCheckpoint("code:701") || !invalidUploadCheckpoint("no such uploadId") || invalidUploadCheckpoint("i/o timeout") {
		t.Fatal("server-invalidated session classification failed")
	}
	checkpoint.discard()
	checkpoint.restore()
	if got := confirmedUploadBytes(state, cfg, "files/", file); got != 0 {
		t.Fatal("invalidated session was restored")
	}
}
