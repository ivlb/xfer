package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qiniu-kit/xfer/apps/relay/internal/lock"
	"github.com/qiniu/go-sdk/v7/storage"
	"golang.org/x/sync/errgroup"
)

type uploadFile struct {
	Path   string
	SHA256 string
	Size   int64
}

func uploadID(values ...string) string {
	b, _ := json.Marshal(values)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// Snapshot bytes before deriving the identity; unchanged retries retain the original inode and mtime.
func snapshotUpload(ctx context.Context, source, dest string, single bool) ([]uploadFile, error) {
	var files []uploadFile
	copyFile := func(path, rel string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if strings.ContainsAny(rel, "\t\r\n") {
			return errors.New("upload file names cannot contain tab or newline")
		}
		beforeOpen, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !beforeOpen.Mode().IsRegular() {
			return errors.New("upload source must contain only regular files")
		}
		in, err := openUploadSource(path)
		if err != nil {
			return err
		}
		defer in.Close()
		before, err := in.Stat()
		if err != nil || !before.Mode().IsRegular() {
			return errors.New("upload source must contain only regular files")
		}
		hash := sha256.New()
		var writer io.Writer = hash
		var out *os.File
		if dest != "" {
			target := filepath.Join(dest, rel)
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			out, err = os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			writer = io.MultiWriter(out, hash)
		}
		n, err := io.Copy(writer, &uploadReader{ctx, in})
		var closeErr error
		if out != nil {
			closeErr = out.Close()
		}
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		after, err := in.Stat()
		if err != nil || n != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
			return errors.New("upload source changed while preparing; retry with a stable source")
		}
		files = append(files, uploadFile{filepath.ToSlash(rel), fmt.Sprintf("%x", hash.Sum(nil)), n})
		return nil
	}
	if single {
		err := copyFile(source, filepath.Base(source))
		return files, err
	}
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		return copyFile(path, rel)
	})
	return files, err
}

type uploadReader struct {
	ctx context.Context
	in  io.Reader
}

func (r *uploadReader) Read(b []byte) (int, error) {
	if r.ctx.Err() != nil {
		return 0, r.ctx.Err()
	}
	return r.in.Read(b)
}

func uploadWorkflowFiles(ctx context.Context, tool string, cfg workflowConfig, data string, args []string, out, stderr io.Writer) error {
	return uploadWorkflow(ctx, tool, cfg, data, args, out, stderr, nil)
}

type imageUpload struct {
	archive      string
	beforeCommit func() error
}

func uploadWorkflow(ctx context.Context, tool string, cfg workflowConfig, data string, args []string, out, stderr io.Writer, image *imageUpload) error {
	if len(args) != 3 || (args[0] != "file" && args[0] != "dir") {
		return errors.New("invalid upload invocation")
	}
	source, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}
	// Keep the requested basename even when a single file is a symlink.
	origin := source
	root := filepath.Join(data, "workflow", "uploads")
	if args[0] == "dir" {
		source, err = filepath.EvalSymlinks(source)
		if err != nil {
			return err
		}
		sourceInfo, err := os.Stat(source)
		if err != nil {
			return err
		}
		for _, statePath := range []string{data, root} {
			contained, err := uploadSourceContains(sourceInfo, statePath)
			if err != nil {
				return err
			}
			if contained {
				return errors.New("upload source directory must not contain the Xfer data or upload-state directory")
			}
		}
	}
	fileWorkers, err := strconv.Atoi(envOr("THREAD_COUNT", "4"))
	if err != nil || fileWorkers < 1 {
		return errors.New("THREAD_COUNT must be a positive integer")
	}
	prefix := strings.TrimSuffix(args[2], "/") + "/"
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	prep, err := os.MkdirTemp(root, ".prepare-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(prep)
	files, err := snapshotUpload(ctx, source, filepath.Join(prep, "payload"), args[0] == "file")
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("upload source has no files")
	}
	manifest, _ := json.Marshal(files)
	configID := uploadID(cfg.AccessKey, cfg.SecretKey, cfg.Bucket, prefix)
	if image != nil {
		origin = "auto-image:" + image.archive
		if len(files) != len(imageSuffixes) {
			return errors.New("prepared image does not contain the expected archive and sidecars")
		}
		for i, suffix := range imageSuffixes {
			if files[i].Path != image.archive+suffix {
				return errors.New("prepared image does not match the requested Kodo keys")
			}
		}
	} else if sourceImage := os.Getenv("XFER_UPLOAD_IMAGE_SOURCE"); sourceImage != "" {
		origin = "image:" + sourceImage
	}
	id := uploadID(configID, origin, string(manifest))
	// Lock each destination independently, including overlapping directory/single-file invocations.
	var locks []*lock.Handle
	defer func() {
		for _, handle := range locks {
			handle.Release()
		}
	}()
	for _, file := range files {
		key := uploadID(cfg.Bucket, prefix+file.Path)
		handle, err := lock.Acquire(filepath.Join(root, "locks", key+".lock"))
		if err != nil {
			return fmt.Errorf("upload destination is busy or cannot be locked: %w", err)
		}
		locks = append(locks, handle)
	}
	if image != nil {
		if err := image.beforeCommit(); err != nil {
			return err
		}
		fileWorkers = 1 // An archive conflict must stop before any sidecar is written.
	}
	state := filepath.Join(root, id)
	if _, err := os.Stat(state); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(prep, "manifest.json"), manifest, 0600); err != nil {
			return err
		}
		if err := os.Rename(prep, state); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		// Never trust a damaged or manually replaced persistent snapshot.
		check, err := snapshotUpload(ctx, filepath.Join(state, "payload"), "", false)
		if err != nil {
			return err
		}
		got, _ := json.Marshal(check)
		if !bytes.Equal(got, manifest) {
			return errors.New("saved upload snapshot changed; refusing to reuse checkpoints")
		}
	}
	// Private qshell workspace prevents account selection races with other uploads or installed tools.
	login := exec.CommandContext(ctx, tool, "--local", "account", "-w", cfg.AccessKey, cfg.SecretKey, "xfer-upload")
	login.Dir = state
	if os.Getenv("XFER_UPLOAD_CHILD") != "1" {
		cancelWorkflowTree(login)
	}
	if err := login.Run(); err != nil {
		return errors.New("Kodo account setup failed; checkpoints preserved")
	}
	started := time.Now()
	fmt.Fprintln(out, "上传已开始；等待分片确认。")
	var outputMutex sync.Mutex
	out, stderr = uploadWriter{&outputMutex, out}, uploadWriter{&outputMutex, stderr}
	var uploads errgroup.Group
	uploads.SetLimit(min(fileWorkers, len(files)))
	for _, file := range files {
		put := func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			receipt := filepath.Join(state, uploadID(file.Path)+".done")
			if image == nil {
				if b, err := os.ReadFile(receipt); err == nil && string(b) == file.SHA256 {
					return nil
				}
			}
			if err := uploadSnapshotFile(ctx, tool, cfg, state, prefix, file, started, out, stderr, image); err != nil {
				if image != nil && file.Path != image.archive && errors.Is(err, errUploadObjectExists) {
					return fmt.Errorf("Kodo sidecar %q already exists; current object set preserved", prefix+file.Path)
				}
				return err
			}
			return os.WriteFile(receipt, []byte(file.SHA256), 0600)
		}
		if image != nil {
			if err := put(); err != nil {
				return err
			}
		} else if ctx.Err() == nil {
			uploads.Go(put)
		}
	}
	if err := uploads.Wait(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	fmt.Fprintln(out, "上传完成；七牛已确认成功。")
	if os.Getenv("DELETE_LOCAL_AFTER_UPLOAD") != "0" {
		if err := os.RemoveAll(state); err != nil {
			fmt.Fprintln(stderr, "上传成功；无法清理本地上传状态。")
		}
	}
	return nil
}

func uploadSnapshotFile(ctx context.Context, tool string, cfg workflowConfig, state, prefix string, file uploadFile, started time.Time, out, stderr io.Writer, image *imageUpload) error {
	for attempt := 1; attempt <= 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		operation := "fput"
		if file.Size >= 8<<20 {
			operation = "rput"
		}
		cmdArgs := []string{"--local", operation, cfg.Bucket, prefix + file.Path,
			filepath.Join(state, "payload", filepath.FromSlash(file.Path)), "--silence"}
		if operation == "rput" {
			cmdArgs = append(cmdArgs, "--resumable-api-v2")
		}
		if image == nil && os.Getenv("OVERWRITE") == "1" {
			cmdArgs = append(cmdArgs, "--overwrite")
		}
		cmd := exec.CommandContext(ctx, tool, cmdArgs...)
		cmd.Dir = state
		if os.Getenv("XFER_UPLOAD_CHILD") != "1" {
			cancelWorkflowTree(cmd)
		}
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		checkpoint := uploadCheckpoint{state: state, cfg: cfg, prefix: prefix, file: file}
		checkpoint.restore()
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("cannot start qshell: %w", err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		tick := time.NewTicker(5 * time.Second)
		recordTick := time.NewTicker(100 * time.Millisecond)
		var err error
	wait:
		for {
			select {
			case err = <-done:
				break wait
			case <-recordTick.C:
				checkpoint.retain()
			case <-tick.C:
				if confirmed := confirmedUploadBytes(state, cfg, prefix, file); confirmed > 0 {
					fmt.Fprintf(out, "上传耗时 %ds；已确认分片 %d/%d 字节，等待对象确认。\n", int(time.Since(started).Seconds()), confirmed, file.Size)
				} else {
					fmt.Fprintf(out, "上传耗时 %ds；等待分片确认（无可靠字节进度）。\n", int(time.Since(started).Seconds()))
				}
			}
		}
		tick.Stop()
		recordTick.Stop()
		checkpoint.retain()
		text := output.String()
		if invalidUploadCheckpoint(text) {
			checkpoint.discard()
		} else if err != nil || !uploadConfirmed(text) || ctx.Err() != nil {
			checkpoint.restore()
		}
		logfile := filepath.Join(state, fmt.Sprintf("%s-attempt-%d.log", uploadID(file.Path), attempt))
		if writeErr := os.WriteFile(logfile, output.Bytes(), 0600); writeErr != nil {
			return writeErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && uploadConfirmed(text) {
			return nil
		}
		if image != nil && attempt == 1 && uploadObjectExists.MatchString(text) {
			return errUploadObjectExists
		}
		if attempt == 3 || !retryableUpload(text) {
			return fmt.Errorf("Kodo upload failed (attempt %d/3); private diagnostics and checkpoints: %s", attempt, state)
		}
		delay := time.Duration(1<<uint(attempt-1)) * time.Second
		fmt.Fprintf(stderr, "临时网络错误；%ds 后重试（%d/3），保留已确认分片。\n", int(delay.Seconds()), attempt+1)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return errors.New("upload failed")
}

type uploadWriter struct {
	mu  *sync.Mutex
	out io.Writer
}

func (w uploadWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.out.Write(b)
}

func uploadSourceContains(source os.FileInfo, statePath string) (bool, error) {
	path, err := resolveUploadPath(statePath)
	if err != nil {
		return false, err
	}
	// SameFile respects the volume's case rules; missing tails cannot conceal an existing source ancestor.
	for {
		info, err := os.Stat(path)
		if err == nil && os.SameFile(source, info) {
			return true, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false, nil
		}
		path = parent
	}
}

// Resolve existing ancestors before appending missing components, without creating state beneath the source.
func resolveUploadPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil || !os.IsNotExist(err) {
		return resolved, err
	}
	parent, err := resolveUploadPath(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func readUploadCheckpoint(state string, cfg workflowConfig, prefix string, file uploadFile) (string, []byte, int64) {
	payload := filepath.Join(state, "payload", filepath.FromSlash(file.Path))
	info, err := os.Stat(payload)
	if err != nil {
		return "", nil, 0
	}
	key := (&storage.FileRecorder{}).GenerateRecorderKey([]string{
		cfg.AccessKey, cfg.Bucket, prefix + file.Path, "v2", payload, strconv.Itoa(4 << 20),
	}, info)
	var confirmed int64
	var found string
	var recordBytes []byte
	filepath.WalkDir(filepath.Join(state, "users"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != key {
			return nil
		}
		var record struct {
			Version string `json:"v"`
			Size    int64  `json:"s"`
			Mtime   int64  `json:"m"`
			Expires int64  `json:"e"`
			Parts   []struct {
				Offset int64  `json:"o"`
				Size   int64  `json:"s"`
				Etag   string `json:"e"`
			} `json:"c"`
		}
		b, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(b, &record) != nil || record.Version != "1.0.0" || record.Size != file.Size || record.Mtime != info.ModTime().UnixNano() || record.Expires <= time.Now().Unix() {
			return nil
		}
		seen := map[int64]bool{}
		var count int64
		for _, part := range record.Parts {
			if part.Etag == "" || part.Size <= 0 || part.Size > 4<<20 || part.Offset < 0 || part.Offset%(4<<20) != 0 || part.Offset > file.Size-part.Size || seen[part.Offset] {
				return nil
			}
			seen[part.Offset] = true
			count += part.Size
		}
		confirmed = count
		found, recordBytes = path, b
		return nil
	})
	return found, recordBytes, confirmed
}

func confirmedUploadBytes(state string, cfg workflowConfig, prefix string, file uploadFile) int64 {
	_, _, confirmed := readUploadCheckpoint(state, cfg, prefix, file)
	return confirmed
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

var uploadSuccessHash = regexp.MustCompile(`(?m)Hash:\s*\S+`)
var uploadObjectExists = regexp.MustCompile(`(?i)(?:status(?: code)?|code|http)[" :=]+614\b`)
var errUploadObjectExists = errors.New("Kodo archive already exists")

func uploadConfirmed(text string) bool {
	return strings.Contains(text, "File FlowInfo") && uploadSuccessHash.MatchString(text)
}

var temporaryUploadStatus = regexp.MustCompile(`(?i)(?:status(?: code)?|code|http)[" :=]+(?:408|429|500|502|503|504)\b`)
var permanentUploadStatus = regexp.MustCompile(`(?i)(?:status(?: code)?|code|http)[" :=]+(?:400|401|403|404|612|614|701)\b`)

func retryableUpload(text string) bool {
	text = strings.ToLower(text)
	if permanentUploadStatus.MatchString(text) {
		return false
	}
	for _, word := range []string{"bad token", "invalid token", "access denied", "unauthorized", "forbidden", "file exists", "invalid config", "invalid access", "no such file"} {
		if strings.Contains(text, word) {
			return false
		}
	}
	if temporaryUploadStatus.MatchString(text) {
		return true
	}
	for _, word := range []string{"broken pipe", "connection reset", "unexpected eof", "\": eof", "i/o timeout", "tls handshake timeout", "connection refused", "temporarily unavailable"} {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
