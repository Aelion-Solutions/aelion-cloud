package sftp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	pkgsftp "github.com/pkg/sftp"
)

func TestBoundedFileWriter_AppendModeWritesAndEnforcesMaxSize(t *testing.T) {
	origServers := config.C.Paths.Servers
	origMax := maxSFTPFileSize
	t.Cleanup(func() {
		config.C.Paths.Servers = origServers
		maxSFTPFileSize = origMax
	})

	root := t.TempDir()
	config.C.Paths.Servers = root
	srvDir := filepath.Join(root, "srv-append")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(srvDir, "notes.txt")
	if err := os.WriteFile(targetFile, []byte("hello "), 0o644); err != nil {
		t.Fatal(err)
	}

	maxSFTPFileSize = 16
	h := &sftpHandler{
		jails: []Jail{{ServerID: "srv-append", Folder: "main", Writable: true}},
	}

	// Build a Request with SSH_FXF_WRITE | SSH_FXF_APPEND | SSH_FXF_CREAT (flags = 0x02 | 0x04 | 0x08 = 0x0e).
	req := &pkgsftp.Request{
		Method:   "Put",
		Filepath: "/main/notes.txt",
		Flags:    0x02 | 0x04 | 0x08,
	}
	writerAt, err := h.Filewrite(req)
	if err != nil {
		t.Fatalf("Filewrite(O_APPEND): %v", err)
	}
	bfw, ok := writerAt.(*boundedFileWriter)
	if !ok || !bfw.appendMode {
		t.Fatalf("expected boundedFileWriter in appendMode, got %T (append=%v)", writerAt, ok && bfw.appendMode)
	}
	defer func() { _ = bfw.Close() }()

	// WriteAt on an O_APPEND descriptor must succeed (not fail with Go stdlib errWriteAtInAppendMode).
	n, err := bfw.WriteAt([]byte("world"), 0)
	if err != nil || n != 5 {
		t.Fatalf("WriteAt append #1 = (%d, %v), want (5, nil)", n, err)
	}
	n, err = bfw.WriteAt([]byte("!"), 0)
	if err != nil || n != 1 {
		t.Fatalf("WriteAt append #2 = (%d, %v), want (1, nil)", n, err)
	}

	// Exceeding maxSFTPFileSize (12 + 10 > 16) must be rejected cleanly.
	if _, err := bfw.WriteAt([]byte("0123456789"), 0); err == nil || !strings.Contains(err.Error(), "exceeds maximum limit") {
		t.Fatalf("expected size limit error on append overflow, got %v", err)
	}

	if err := bfw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello world!" {
		t.Fatalf("appended file content = %q, want %q", string(got), "hello world!")
	}
}
