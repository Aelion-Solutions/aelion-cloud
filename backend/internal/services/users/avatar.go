package users

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// AvatarsDir returns the avatar storage directory under the panel data dir.
func AvatarsDir() string {
	return filepath.Join(appdir.DataDir(), "uploads", "avatars")
}

// AvatarURL ports getAvatarUrl.
func AvatarURL(filename string) string {
	if filename == "" {
		return ""
	}
	return "/uploads/avatars/" + filepath.Base(filename)
}

// DeleteAvatarFile ports deleteAvatarFile (path-traversal safe, ENOENT quiet).
func (s *Service) DeleteAvatarFile(filename string) {
	if filename == "" {
		return
	}
	safe := filepath.Base(filename)
	path := filepath.Join(AvatarsDir(), safe)
	if err := os.Remove(path); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Error("Failed to delete avatar "+safe, "error", err)
		}
		return
	}
	s.log.Info("Avatar deleted: " + safe)
}

// UploadAvatar ports uploadAvatar: point the user at the new file, then
// remove the previous one.
func (s *Service) UploadAvatar(ctx context.Context, userID, filename string) (string, *UserData, *common.ServiceError) {
	current, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		s.log.Error("uploadAvatar error", "error", err)
		return "", nil, common.Err("Failed to upload avatar", "UPLOAD_ERROR")
	}

	avatarURL := AvatarURL(filename)
	if avatarURL == "" {
		return "", nil, common.Err("Failed to generate avatar URL", "UPLOAD_ERROR")
	}

	if err := s.q.UpdateUserAvatar(ctx, db.UpdateUserAvatarParams{ID: userID, AvatarUrl: &avatarURL}); err != nil {
		s.log.Error("uploadAvatar error", "error", err)
		return "", nil, common.Err("Failed to upload avatar", "UPLOAD_ERROR")
	}

	if current.AvatarUrl != nil && *current.AvatarUrl != "" {
		parts := strings.Split(*current.AvatarUrl, "/")
		if old := parts[len(parts)-1]; old != "" {
			s.DeleteAvatarFile(old)
		}
	}

	user, svcErr := s.CurrentUser(ctx, userID)
	if svcErr != nil {
		if svcErr.Code == "NOT_FOUND" {
			return "", nil, common.Err("User not found", "NOT_FOUND")
		}
		return "", nil, common.Err("Failed to upload avatar", "UPLOAD_ERROR")
	}

	s.log.Info("User " + userID + " uploaded new avatar")
	return avatarURL, user, nil
}

// DeleteAvatar ports deleteAvatar.
func (s *Service) DeleteAvatar(ctx context.Context, userID string) (*UserData, *common.ServiceError) {
	current, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		s.log.Error("deleteAvatar error", "error", err)
		return nil, common.Err("Failed to delete avatar", "DELETE_ERROR")
	}
	if current.AvatarUrl == nil || *current.AvatarUrl == "" {
		return nil, common.Err("Avatar not found", "NOT_FOUND")
	}

	parts := strings.Split(*current.AvatarUrl, "/")
	if filename := parts[len(parts)-1]; filename != "" {
		s.DeleteAvatarFile(filename)
	}

	if err := s.q.UpdateUserAvatar(ctx, db.UpdateUserAvatarParams{ID: userID, AvatarUrl: nil}); err != nil {
		s.log.Error("deleteAvatar error", "error", err)
		return nil, common.Err("Failed to delete avatar", "DELETE_ERROR")
	}

	user, svcErr := s.CurrentUser(ctx, userID)
	if svcErr != nil {
		if svcErr.Code == "NOT_FOUND" {
			return nil, common.Err("User not found", "NOT_FOUND")
		}
		return nil, common.Err("Failed to delete avatar", "DELETE_ERROR")
	}

	s.log.Info("User " + userID + " deleted avatar")
	return user, nil
}
