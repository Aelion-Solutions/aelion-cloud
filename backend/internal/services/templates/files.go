// files.go ports backend/services/templates/files.ts.
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// UploadFilesResult is returned after a multipart upload.
type UploadFilesResult struct {
	UploadedCount int        `json:"uploadedCount"`
	Files         []FileMeta `json:"files"`
	TotalSize     int64      `json:"totalSize"`
	FileCount     int32      `json:"fileCount"`
}

// UploadedFile is one staged upload from the HTTP handler.
type UploadedFile struct {
	TempPath     string
	OriginalName string
}

// UploadFiles moves staged files into the template tree.
func (s *Service) UploadFiles(ctx context.Context, id string, files []UploadedFile, opts UploadOptions) (UploadFilesResult, *common.ServiceError) {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return UploadFilesResult{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return UploadFilesResult{}, common.Err("Failed to upload files", "UPLOAD_ERROR")
	}
	if len(files) == 0 {
		return UploadFilesResult{}, common.Err("No files provided", "NO_FILES")
	}
	targetBase := SanitizeFilename(opts.TargetPath)
	if targetBase != "" && !IsPathSafeDescendant(id, targetBase) {
		return UploadFilesResult{}, common.Err("Invalid target path", "INVALID_PATH")
	}

	type plannedMove struct{ temp, rel string }
	planned := make([]plannedMove, 0, len(files))
	stagingDirs := map[string]struct{}{}

	for i, file := range files {
		relName := file.OriginalName
		if i < len(opts.RelativePaths) && opts.RelativePaths[i] != "" {
			relName = opts.RelativePaths[i]
		}
		relativePath := SanitizeFilename(relName)
		if !IsRelativeUploadPathValid(relativePath) {
			return UploadFilesResult{}, common.Err("Invalid upload path: "+relativePath, "INVALID_PATH")
		}
		ext := strings.ToLower(filepath.Ext(relativePath))
		if ext != "" {
			if _, ok := AllowedExtensions[ext]; !ok {
				return UploadFilesResult{}, common.Err("File type "+ext+" not allowed", "INVALID_FILE")
			}
		}
		destRel := relativePath
		if targetBase != "" {
			destRel = targetBase + "/" + relativePath
		}
		if !IsPathSafeDescendant(id, destRel) {
			return UploadFilesResult{}, common.Err("Invalid target path", "INVALID_PATH")
		}
		planned = append(planned, plannedMove{temp: file.TempPath, rel: filepath.FromSlash(destRel)})
		stagingDirs[filepath.Dir(file.TempPath)] = struct{}{}
	}

	if !IsPathSafe(id, "") {
		return UploadFilesResult{}, common.Err("Invalid template ID", "INVALID_PATH")
	}
	storageAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return UploadFilesResult{}, common.Err("Invalid template path", "INVALID_PATH")
	}
	templateDir := filepath.Clean(filepath.Join(storageAbs, filepath.Base(id)))
	if !strings.HasPrefix(templateDir, storageAbs+string(filepath.Separator)) {
		return UploadFilesResult{}, common.Err("Invalid template path", "INVALID_PATH")
	}

	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		return UploadFilesResult{}, common.Err(err.Error(), "UPLOAD_ERROR")
	}
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return UploadFilesResult{}, common.Err(err.Error(), "UPLOAD_ERROR")
	}
	defer func() { _ = tplRoot.Close() }()

	for _, move := range planned {
		if parent := filepath.Dir(move.rel); parent != "." && parent != "" {
			if err := mkdirAllInRoot(tplRoot, parent); err != nil {
				return UploadFilesResult{}, common.Err(err.Error(), "UPLOAD_ERROR")
			}
		}
		if st, statErr := tplRoot.Lstat(move.rel); statErr == nil && st.Mode()&os.ModeSymlink != 0 {
			return UploadFilesResult{}, common.Err("Symlinks are not allowed in template paths", "INVALID_PATH")
		}
		if err := moveUploadedFileIntoRoot(tplRoot, move.temp, move.rel); err != nil {
			return UploadFilesResult{}, common.Err(err.Error(), "UPLOAD_ERROR")
		}
	}
	for dir := range stagingDirs {
		_ = os.RemoveAll(dir)
	}

	return s.finalizeFileMutation(ctx, id)
}

func moveUploadedFileIntoRoot(tplRoot *os.Root, source, destRel string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	out, err := tplRoot.OpenFile(destRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		_ = in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeInErr := in.Close()
	closeOutErr := out.Close()
	if copyErr != nil {
		_ = tplRoot.Remove(destRel)
		return copyErr
	}
	if closeOutErr != nil {
		return closeOutErr
	}
	if closeInErr != nil {
		return closeInErr
	}
	return os.Remove(source)
}

// ExtractZip imports a ZIP archive into a template.
func (s *Service) ExtractZip(ctx context.Context, id string, zipPath string, clearExisting bool) (UploadFilesResult, *common.ServiceError) {
	template, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return UploadFilesResult{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return UploadFilesResult{}, common.Err("Failed to extract ZIP file", "EXTRACT_ERROR")
	}
	if !IsPathSafe(template.ID, "") {
		return UploadFilesResult{}, common.Err("Invalid template ID", "INVALID_PATH")
	}
	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()

	templateDir := filepath.Clean(filepath.Join(filepath.Clean(StorageDir), filepath.Base(template.ID)))
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		return UploadFilesResult{}, common.Err("Failed to extract ZIP file", "EXTRACT_ERROR")
	}
	stagingDir, err := os.MkdirTemp(templateDir, ".extract-staging-*")
	if err != nil {
		return UploadFilesResult{}, common.Err("Failed to extract ZIP file", "EXTRACT_ERROR")
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()
	stagingName := filepath.Base(stagingDir)

	if err := ExtractZipToTemplate(template.ID, zipPath, stagingName); err != nil {
		if ze, ok := err.(*ZipSecurityError); ok {
			return UploadFilesResult{}, common.Err(ze.Message, ze.Code)
		}
		return UploadFilesResult{}, common.Err("Failed to extract ZIP file", "EXTRACT_ERROR")
	}
	stagedSize := directorySizeBytes(stagingDir)
	if stagedSize > MaxTemplateSize {
		return UploadFilesResult{}, common.Err("Extracted content exceeds maximum size limit of 5GB", "SIZE_LIMIT")
	}
	if !clearExisting {
		existingSize := directorySizeBytes(templateDir) - stagedSize
		if existingSize+stagedSize > MaxTemplateSize {
			return UploadFilesResult{}, common.Err("Extracted content exceeds maximum size limit of 5GB", "SIZE_LIMIT")
		}
	}
	if clearExisting {
		entries, _ := os.ReadDir(templateDir)
		for _, entry := range entries {
			name := entry.Name()
			if name == stagingName || IsHiddenTemplatePath(name) {
				continue
			}
			_ = os.RemoveAll(filepath.Join(templateDir, name))
		}
	}
	if err := moveDirectoryContents(stagingDir, templateDir); err != nil {
		return UploadFilesResult{}, common.Err("Failed to extract ZIP file", "EXTRACT_ERROR")
	}
	_ = os.RemoveAll(stagingDir)

	result, svcErr := s.finalizeFileMutation(ctx, id)
	if svcErr != nil {
		return result, svcErr
	}
	_ = template
	return result, nil
}

func directorySizeBytes(rootDir string) int64 {
	var total int64
	_ = filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		rel, rErr := filepath.Rel(rootDir, path)
		if rErr == nil && rel != "." && IsHiddenTemplatePath(filepath.ToSlash(rel)) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			total += info.Size()
		}
		return nil
	})
	return total
}

func (s *Service) finalizeFileMutation(ctx context.Context, id string) (UploadFilesResult, *common.ServiceError) {
	scan, err := ScanTemplateDirectory(id)
	if err != nil {
		return UploadFilesResult{}, common.Err("Failed to upload files", "UPLOAD_ERROR")
	}
	if scan.TotalSize > MaxTemplateSize {
		return UploadFilesResult{}, common.Err("Template exceeds maximum size limit of 5GB", "SIZE_LIMIT")
	}
	template, err := s.q.GetTemplateByID(ctx, id)
	if err != nil {
		return UploadFilesResult{}, common.Err("Failed to upload files", "UPLOAD_ERROR")
	}
	filesJSON, _ := json.Marshal(scan.Files)
	entry := resolveEntryPointJar(template.EntryPointJar, scan.Files)
	updated, err := s.q.UpdateTemplateFileMetadata(ctx, db.UpdateTemplateFileMetadataParams{
		ID:            id,
		Files:         filesJSON,
		TotalSize:     scan.TotalSize,
		FileCount:     scan.FileCount,
		Checksum:      &scan.Checksum,
		EntryPointJar: entry,
	})
	if err != nil {
		return UploadFilesResult{}, common.Err("Failed to upload files", "UPLOAD_ERROR")
	}
	_ = s.q.MarkSyncedTemplateNodeSyncOutdated(ctx, id)
	s.NotifyChanged(id)
	PruneTemplateArchives(id, scan.Checksum, maxRetainedPreviousArchives)
	return UploadFilesResult{
		UploadedCount: len(scan.Files),
		Files:         scan.Files,
		TotalSize:     updated.TotalSize,
		FileCount:     updated.FileCount,
	}, nil
}

// GetFiles returns stored file metadata for a template.
func (s *Service) GetFiles(ctx context.Context, id string) (UploadFilesResult, *common.ServiceError) {
	row, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return UploadFilesResult{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return UploadFilesResult{}, common.Err("Failed to fetch files", "FETCH_ERROR")
	}
	return UploadFilesResult{
		Files:     parseFilesJSON(row.Files),
		TotalSize: row.TotalSize,
		FileCount: row.FileCount,
	}, nil
}

// ReadFileContent returns editable text file content.
func (s *Service) ReadFileContent(_ context.Context, id, filePath string) (map[string]any, *common.ServiceError) {
	normalized := normalizeTemplatePath(filePath)
	if !IsPathSafeDescendant(id, normalized) {
		return nil, common.Err("Invalid file path", "INVALID_PATH")
	}
	templateDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(id)))
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return nil, common.Err("File not found", "NOT_FOUND")
	}
	defer func() { _ = tplRoot.Close() }()
	rel := filepath.FromSlash(strings.TrimPrefix(normalized, "./"))
	info, err := tplRoot.Lstat(rel)
	if err != nil {
		return nil, common.Err("File not found", "NOT_FOUND")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, common.Err("Invalid file path", "INVALID_PATH")
	}
	ext := strings.ToLower(filepath.Ext(normalized))
	if _, ok := EditableExtensions[ext]; !ok {
		return nil, common.Err("This file type cannot be edited as text", "NOT_EDITABLE")
	}
	if info.Size() > MaxEditableFileSize {
		return nil, common.Err("File is too large to edit (max 1MB)", "FILE_TOO_LARGE")
	}
	f, err := tplRoot.Open(rel)
	if err != nil {
		return nil, common.Err("Failed to read file content", "READ_ERROR")
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, MaxEditableFileSize+1))
	if err != nil {
		return nil, common.Err("Failed to read file content", "READ_ERROR")
	}
	if int64(len(content)) > MaxEditableFileSize {
		return nil, common.Err("File is too large to edit (max 1MB)", "FILE_TOO_LARGE")
	}
	return map[string]any{"content": string(content), "size": info.Size(), "path": normalized}, nil
}

// WriteFileContent saves editable text content.
func (s *Service) WriteFileContent(ctx context.Context, id, filePath, content string) (map[string]any, *common.ServiceError) {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err("Failed to save file content", "WRITE_ERROR")
	}
	normalized := normalizeTemplatePath(filePath)
	if !IsPathSafeDescendant(id, normalized) {
		return nil, common.Err("Invalid file path", "INVALID_PATH")
	}
	ext := strings.ToLower(filepath.Ext(normalized))
	if _, ok := EditableExtensions[ext]; !ok {
		return nil, common.Err("This file type cannot be edited as text", "NOT_EDITABLE")
	}
	if int64(len(content)) > MaxEditableFileSize {
		return nil, common.Err("Content is too large (max 1MB)", "CONTENT_TOO_LARGE")
	}
	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()
	templateDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(id)))
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		return nil, common.Err("Failed to save file content", "WRITE_ERROR")
	}
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return nil, common.Err("Failed to save file content", "WRITE_ERROR")
	}
	defer func() { _ = tplRoot.Close() }()
	rel := filepath.FromSlash(strings.TrimPrefix(normalized, "./"))
	if parent := filepath.Dir(rel); parent != "." && parent != "" {
		if err := mkdirAllInRoot(tplRoot, parent); err != nil {
			return nil, common.Err("Failed to save file content", "WRITE_ERROR")
		}
	}
	if linfo, lerr := tplRoot.Lstat(rel); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		return nil, common.Err("Invalid file path", "INVALID_PATH")
	}
	out, err := tplRoot.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, common.Err("Failed to save file content", "WRITE_ERROR")
	}
	_, writeErr := out.Write([]byte(content))
	closeErr := out.Close()
	if writeErr != nil || closeErr != nil {
		return nil, common.Err("Failed to save file content", "WRITE_ERROR")
	}
	_, svcErr := s.finalizeFileMutation(ctx, id)
	if svcErr != nil {
		return nil, svcErr
	}
	return map[string]any{"path": normalized, "size": len(content)}, nil
}

// DeleteFile removes a file or folder from a template.
func (s *Service) DeleteFile(ctx context.Context, id, filePath string) *common.ServiceError {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to delete file", "DELETE_ERROR")
	}
	normalized := normalizeTemplatePath(filePath)
	if !IsPathSafeDescendant(id, normalized) {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()
	templateDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(id)))
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return common.Err("File not found", "NOT_FOUND")
	}
	defer func() { _ = tplRoot.Close() }()
	rel := filepath.FromSlash(strings.TrimPrefix(normalized, "./"))
	info, err := tplRoot.Lstat(rel)
	if err != nil {
		return common.Err("File not found", "NOT_FOUND")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		err = tplRoot.Remove(rel)
	} else if info.IsDir() {
		err = tplRoot.RemoveAll(rel)
	} else {
		err = tplRoot.Remove(rel)
	}
	if err != nil {
		return common.Err("Failed to delete file", "DELETE_ERROR")
	}
	_, svcErr := s.finalizeFileMutation(ctx, id)
	return svcErr
}

// MoveFile renames/moves a template path.
func (s *Service) MoveFile(ctx context.Context, id, sourcePath, targetPath string) *common.ServiceError {
	template, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to move file", "MOVE_ERROR")
	}
	src := normalizeTemplatePath(sourcePath)
	dst := normalizeTemplatePath(targetPath)
	if !IsPathSafeDescendant(id, src) || !IsPathSafeDescendant(id, dst) {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	if !IsRelativeUploadPathValid(dst) {
		return common.Err("Invalid target file path or extension", "INVALID_FILE")
	}
	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()
	templateDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(id)))
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return common.Err("Source file not found", "NOT_FOUND")
	}
	defer func() { _ = tplRoot.Close() }()
	relSrc := filepath.FromSlash(strings.TrimPrefix(src, "./"))
	relDst := filepath.FromSlash(strings.TrimPrefix(dst, "./"))
	srcInfo, err := tplRoot.Lstat(relSrc)
	if err != nil {
		return common.Err("Source file not found", "NOT_FOUND")
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	if _, err := tplRoot.Lstat(relDst); err == nil {
		return common.Err("Target path already exists", "CONFLICT")
	}
	if parent := filepath.Dir(relDst); parent != "." && parent != "" {
		if err := mkdirAllInRoot(tplRoot, parent); err != nil {
			return common.Err("Failed to move file", "MOVE_ERROR")
		}
	}
	if err := tplRoot.Rename(relSrc, relDst); err != nil {
		return common.Err("Failed to move file", "MOVE_ERROR")
	}
	scan, err := ScanTemplateDirectory(id)
	if err != nil {
		return common.Err("Failed to move file", "MOVE_ERROR")
	}
	filesJSON, _ := json.Marshal(scan.Files)
	var entry *string
	if template.EntryPointJar != nil {
		switch {
		case *template.EntryPointJar == src:
			entry = &dst
		case strings.HasPrefix(*template.EntryPointJar, src+"/"):
			replaced := strings.Replace(*template.EntryPointJar, src, dst, 1)
			entry = &replaced
		default:
			entry = resolveEntryPointJar(template.EntryPointJar, scan.Files)
		}
	}
	if _, err := s.q.UpdateTemplateFileMetadata(ctx, db.UpdateTemplateFileMetadataParams{
		ID: id, Files: filesJSON, TotalSize: scan.TotalSize, FileCount: scan.FileCount,
		Checksum: &scan.Checksum, EntryPointJar: entry,
	}); err != nil {
		return common.Err("Failed to move file", "MOVE_ERROR")
	}
	_ = s.q.MarkSyncedTemplateNodeSyncOutdated(ctx, id)
	s.NotifyChanged(id)
	return nil
}

// CopyFile copies a file or directory within the template tree.
func (s *Service) CopyFile(ctx context.Context, id, sourcePath, destPath string) *common.ServiceError {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to copy file", "COPY_ERROR")
	}
	src := normalizeTemplatePath(sourcePath)
	dst := normalizeTemplatePath(destPath)
	if !IsPathSafeDescendant(id, src) || !IsPathSafeDescendant(id, dst) {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	if !IsRelativeUploadPathValid(dst) {
		return common.Err("Invalid target file path or extension", "INVALID_FILE")
	}
	if dst == src || strings.HasPrefix(dst, src+"/") {
		return common.Err("Cannot copy a directory into itself", "INVALID_PATH")
	}
	mu := lockTemplate(id)
	mu.Lock()
	defer mu.Unlock()
	storageAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	templateDir := filepath.Clean(filepath.Join(storageAbs, filepath.Base(id)))
	if !strings.HasPrefix(templateDir, storageAbs+string(filepath.Separator)) {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return common.Err("Source file not found", "NOT_FOUND")
	}
	defer func() { _ = tplRoot.Close() }()

	relSrc := filepath.FromSlash(strings.TrimPrefix(src, "./"))
	relDst := filepath.FromSlash(strings.TrimPrefix(dst, "./"))
	info, err := tplRoot.Lstat(relSrc)
	if err != nil {
		return common.Err("Source file not found", "NOT_FOUND")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return common.Err("Invalid file path", "INVALID_PATH")
	}
	if _, err := tplRoot.Lstat(relDst); err == nil {
		return common.Err("Target path already exists", "CONFLICT")
	}
	if parent := filepath.Dir(relDst); parent != "." && parent != "" {
		if err := mkdirAllInRoot(tplRoot, parent); err != nil {
			return common.Err("Failed to copy file", "COPY_ERROR")
		}
	}
	if info.IsDir() {
		var copiedBytes int64
		if err := copyTemplateDirInRoot(tplRoot, relSrc, relDst, 0, &copiedBytes); err != nil {
			return common.Err("Failed to copy file", "COPY_ERROR")
		}
	} else {
		var copiedBytes int64
		if err := copyTemplateFileInRoot(tplRoot, relSrc, relDst, &copiedBytes); err != nil {
			return common.Err("Failed to copy file", "COPY_ERROR")
		}
	}
	_, svcErr := s.finalizeFileMutation(ctx, id)
	return svcErr
}

func copyTemplateFileInRoot(root *os.Root, relSrc, relDst string, totalBytes *int64) error {
	st, err := root.Lstat(relSrc)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlinks are not allowed in template paths")
	}
	remaining := int64(MaxTemplateSize) - *totalBytes
	if remaining < 0 || st.Size() > MaxFileSize {
		return fmt.Errorf("template copy exceeds maximum size limit")
	}
	in, err := root.Open(relSrc)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := root.OpenFile(relDst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(in, remaining+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = root.Remove(relDst)
		return copyErr
	}
	if written > remaining {
		_ = root.Remove(relDst)
		return fmt.Errorf("template copy exceeds maximum size limit")
	}
	if closeErr != nil {
		return closeErr
	}
	*totalBytes += written
	return nil
}

func copyTemplateDirInRoot(root *os.Root, relSrc, relDst string, depth int, totalBytes *int64) error {
	if depth > maxPathDepth {
		return fmt.Errorf("template directory depth limit exceeded")
	}
	if err := mkdirAllInRoot(root, relDst); err != nil {
		return err
	}
	dir, err := root.Open(relSrc)
	if err != nil {
		return err
	}
	entries, readErr := dir.ReadDir(-1)
	_ = dir.Close()
	if readErr != nil {
		return readErr
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed in template paths")
		}
		s := filepath.Join(relSrc, e.Name())
		d := filepath.Join(relDst, e.Name())
		if e.IsDir() {
			if err := copyTemplateDirInRoot(root, s, d, depth+1, totalBytes); err != nil {
				return err
			}
		} else if err := copyTemplateFileInRoot(root, s, d, totalBytes); err != nil {
			return err
		}
	}
	return nil
}

// CompressPathsStream builds a ZIP of the given relative template paths into a
// temp file on disk and returns a ReadCloser that removes the file on Close.
func (s *Service) CompressPathsStream(_ context.Context, id string, paths []string) (filename string, rc io.ReadCloser, size int64, svcErr *common.ServiceError) {
	if len(paths) == 0 {
		return "", nil, 0, common.Err("No paths provided", "VALIDATION_ERROR")
	}
	if !IsPathSafe(id, "") {
		return "", nil, 0, common.Err("Invalid template ID", "INVALID_PATH")
	}
	storageAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return "", nil, 0, common.Err("Invalid template path", "INVALID_PATH")
	}
	root := filepath.Clean(filepath.Join(storageAbs, filepath.Base(id)))
	if !strings.HasPrefix(root, storageAbs+string(filepath.Separator)) {
		return "", nil, 0, common.Err("Invalid template path", "INVALID_PATH")
	}
	name, reader, zipSize, err := compressTemplatePathsToFile(root, id, paths)
	if err != nil {
		return "", nil, 0, common.Err(err.Error(), "ZIP_ERROR")
	}
	return name, reader, zipSize, nil
}

// CompressPaths builds a ZIP of the given relative template paths.
func (s *Service) CompressPaths(ctx context.Context, id string, paths []string) (filename string, data []byte, svcErr *common.ServiceError) {
	name, rc, _, svcErr := s.CompressPathsStream(ctx, id, paths)
	if svcErr != nil {
		return "", nil, svcErr
	}
	defer func() { _ = rc.Close() }()
	zipData, err := io.ReadAll(rc)
	if err != nil {
		return "", nil, common.Err(err.Error(), "ZIP_ERROR")
	}
	return name, zipData, nil
}

// CreateFolder creates an empty directory in the template tree.
func (s *Service) CreateFolder(ctx context.Context, id, folderPath string) *common.ServiceError {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to create folder", "CREATE_ERROR")
	}
	normalized := normalizeTemplatePath(folderPath)
	if !IsPathSafeDescendant(id, normalized) {
		return common.Err("Invalid folder path", "INVALID_PATH")
	}
	templateDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(id)))
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		return common.Err("Failed to create folder", "CREATE_ERROR")
	}
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return common.Err("Failed to create folder", "CREATE_ERROR")
	}
	defer func() { _ = tplRoot.Close() }()
	rel := filepath.FromSlash(strings.TrimPrefix(normalized, "./"))
	if err := mkdirAllInRoot(tplRoot, rel); err != nil {
		return common.Err("Failed to create folder", "CREATE_ERROR")
	}
	_, svcErr := s.finalizeFileMutation(ctx, id)
	return svcErr
}

// GetDownloadPath resolves an on-disk path for streaming/download.
func (s *Service) GetDownloadPath(_ context.Context, id, filePath string) (string, *common.ServiceError) {
	if !IsPathSafeDescendant(id, filePath) {
		return "", common.Err("Invalid file path", "INVALID_PATH")
	}
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return "", common.Err("Invalid file path", "INVALID_PATH")
	}
	templateDir := filepath.Clean(filepath.Join(rootAbs, filepath.Base(id)))
	full := filepath.Clean(filepath.Join(templateDir, filepath.FromSlash(filePath)))
	if !strings.HasPrefix(full, templateDir+string(filepath.Separator)) {
		return "", common.Err("Invalid file path", "INVALID_PATH")
	}
	tplRoot, err := os.OpenRoot(templateDir)
	if err != nil {
		return "", common.Err("File not found", "NOT_FOUND")
	}
	defer func() { _ = tplRoot.Close() }()
	rel, err := filepath.Rel(templateDir, full)
	if err != nil {
		return "", common.Err("Invalid file path", "INVALID_PATH")
	}
	info, err := tplRoot.Lstat(rel)
	if err != nil {
		return "", common.Err("File not found", "NOT_FOUND")
	}
	if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
		return "", common.Err("Invalid file path", "INVALID_PATH")
	}
	return full, nil
}

func normalizeTemplatePath(filePath string) string {
	normalized := filepath.ToSlash(filepath.Clean(filePath))
	for strings.HasPrefix(normalized, "../") {
		normalized = strings.TrimPrefix(normalized, "../")
	}
	return normalized
}

func moveDirectoryContents(sourceDir, destinationDir string) error {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		src := filepath.Join(sourceDir, entry.Name())
		dst := filepath.Join(destinationDir, entry.Name())
		if entry.IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			if err := moveDirectoryContents(src, dst); err != nil {
				return err
			}
			_ = os.RemoveAll(src)
			continue
		}
		_ = os.Remove(dst)
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	return nil
}

// StagingDirForUpload returns a unique upload staging directory for a template.
func StagingDirForUpload(templateID string) (string, error) {
	if !IsPathSafe(templateID, ".upload-tmp") {
		return "", fmt.Errorf("invalid template ID")
	}
	parent := filepath.Join(StorageDir, filepath.Base(templateID), ".upload-tmp")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "upload-*")
}
