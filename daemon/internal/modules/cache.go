package modules

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

const (
	maxJarBytes = 100 << 20
	// Unused JARs stay this long, so a rollback doesn't need a new upload.
	cacheRetention = 7 * 24 * time.Hour
	partRetention  = time.Hour
)

var (
	sha256RE   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uploadIDRE = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

// Chunk is one part of a JAR upload. Parts of one upload arrive in order.
type Chunk struct {
	SHA256   string
	UploadID string
	Offset   int64
	Content  []byte
	Final    bool
}

func (s *Store) cachePath(sum string) string {
	return filepath.Join(s.cacheDir, sum+".jar")
}

func hashFile(f io.Reader) (string, error) {
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxJarBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxJarBytes {
		return "", errors.New("module JAR is too large")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return hashFile(f)
}

// cached reports whether the node has an intact copy of the JAR.
func (s *Store) cached(sum string) bool {
	path := s.cachePath(sum)
	got, err := hashPath(path)
	if err != nil {
		return false
	}
	if got != sum {
		_ = os.Remove(path)
		return false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return true
}

// PutChunk appends one part. The last part is checked against the hash before
// the JAR becomes visible in the cache.
func (s *Store) PutChunk(c Chunk) error {
	if !sha256RE.MatchString(c.SHA256) {
		return errors.New("invalid sha256")
	}
	if !uploadIDRE.MatchString(c.UploadID) {
		return errors.New("invalid upload_id")
	}
	if c.Offset < 0 || c.Offset+int64(len(c.Content)) > maxJarBytes {
		return errors.New("module JAR is too large")
	}
	if err := fsperm.MkdirPrivate(s.cacheDir); err != nil {
		return err
	}
	part := filepath.Join(s.cacheDir, c.SHA256+"."+c.UploadID+".part")
	if err := appendPart(part, c); err != nil {
		_ = os.Remove(part)
		return err
	}
	if !c.Final {
		return nil
	}
	got, err := hashPath(part)
	if err == nil && got != c.SHA256 {
		err = errors.New("module JAR doesn't match its sha256")
	}
	if err == nil {
		err = os.Rename(part, s.cachePath(c.SHA256))
	}
	if err != nil {
		_ = os.Remove(part)
		return err
	}
	s.prune(time.Now())
	return nil
}

func appendPart(path string, c Chunk) error {
	flags := os.O_WRONLY
	if c.Offset == 0 {
		flags |= os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, fsperm.PrivateFile)
	if err != nil {
		return err
	}
	end, err := f.Seek(0, io.SeekEnd)
	if err == nil && end != c.Offset {
		err = fmt.Errorf("unexpected chunk offset %d, have %d bytes", c.Offset, end)
	}
	if err == nil {
		_, err = f.Write(c.Content)
	}
	return errors.Join(err, f.Close())
}

// prune removes JARs that no server's set names and that nobody used for a while.
func (s *Store) prune(now time.Time) {
	used, err := s.referenced()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		age := now.Sub(info.ModTime())
		sum, isJar := strings.CutSuffix(e.Name(), ".jar")
		stalePart := strings.HasSuffix(e.Name(), ".part") && age > partRetention
		staleJar := isJar && !used[sum] && age > cacheRetention
		if stalePart || staleJar {
			_ = os.Remove(filepath.Join(s.cacheDir, e.Name()))
		}
	}
}
