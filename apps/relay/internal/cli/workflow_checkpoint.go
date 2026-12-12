package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// qshell's SDK removes its recorder before completing the object; retain observed valid parts until success.
type uploadCheckpoint struct {
	state, prefix string
	cfg           workflowConfig
	file          uploadFile
	last          []byte
}

var expiredUploadStatus = regexp.MustCompile(`(?i)(?:status(?: code)?|code|http)[" :=]+701\b`)

func invalidUploadCheckpoint(text string) bool {
	text = strings.ToLower(text)
	return expiredUploadStatus.MatchString(text) || strings.Contains(text, "no such uploadid") || strings.Contains(text, "upload context expired") || strings.Contains(text, "uploadid is expired")
}

func (c *uploadCheckpoint) discard() {
	if path, _, _ := readUploadCheckpoint(c.state, c.cfg, c.prefix, c.file); path != "" {
		os.Remove(path)
	}
	os.Remove(c.backupPath())
}

type savedUploadCheckpoint struct {
	Path string
	Data json.RawMessage
}

func (c *uploadCheckpoint) backupPath() string {
	return filepath.Join(c.state, ".checkpoint-"+uploadID(c.file.Path)+".json")
}

func (c *uploadCheckpoint) retain() {
	path, data, confirmed := readUploadCheckpoint(c.state, c.cfg, c.prefix, c.file)
	if confirmed == 0 || bytes.Equal(data, c.last) {
		return
	}
	rel, err := filepath.Rel(c.state, path)
	if err != nil || !filepath.IsLocal(rel) {
		return
	}
	b, _ := json.Marshal(savedUploadCheckpoint{rel, data})
	tmp, err := os.CreateTemp(c.state, ".checkpoint-tmp-")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	closeErr := tmp.Close()
	if err == nil && closeErr == nil && os.Rename(tmp.Name(), c.backupPath()) == nil {
		c.last = append(c.last[:0], data...)
	}
}

func (c *uploadCheckpoint) restore() {
	if _, _, confirmed := readUploadCheckpoint(c.state, c.cfg, c.prefix, c.file); confirmed > 0 {
		return
	}
	b, err := os.ReadFile(c.backupPath())
	var saved savedUploadCheckpoint
	if err != nil || json.Unmarshal(b, &saved) != nil || !filepath.IsLocal(saved.Path) || !strings.HasPrefix(saved.Path, "users"+string(filepath.Separator)) || len(filepath.Base(saved.Path)) != 40 {
		return
	}
	var record struct {
		Expires int64 `json:"e"`
	}
	if json.Unmarshal(saved.Data, &record) != nil || record.Expires <= time.Now().Unix() {
		return
	}
	target := filepath.Join(c.state, saved.Path)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return
	}
	if os.WriteFile(target, saved.Data, 0600) != nil {
		return
	}
	// Refuse a stale, damaged or mismatched backup; the same reader validates SDK identity and metadata.
	if _, _, confirmed := readUploadCheckpoint(c.state, c.cfg, c.prefix, c.file); confirmed == 0 {
		os.Remove(target)
	}
}
