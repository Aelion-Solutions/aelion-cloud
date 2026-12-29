package groups

import (
	"context"
	"errors"
	"fmt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// groupVersion is the template version a group server is created from.
type groupVersion struct {
	template db.Template
	// saved means that the template has moved on, so nodes get the saved files.
	saved bool
}

// recordedRevision is the version stored on the server. Without a templates service
// the servers service syncs the files itself.
func (s *Service) recordedRevision(version groupVersion) *int32 {
	if s.templates == nil {
		return nil
	}
	rev := version.template.Revision
	return &rev
}

func deployedTarget(raw []byte) GroupTemplateRolloutTarget {
	deploy := ParseTemplateDeploy(raw)
	return GroupTemplateRolloutTarget{TemplateID: deploy.TemplateID, Revision: deploy.Revision}
}

// resolveGroupVersion picks the template version for a new group server. Without a
// target it is the version the group runs, so edits to the template reach the group
// only through a rollout.
func (s *Service) resolveGroupVersion(ctx context.Context, group db.ListServerGroupsForScalerRow, target *GroupTemplateRolloutTarget) (groupVersion, error) {
	want := deployedTarget(group.TemplateDeploy)
	if target != nil {
		want = *target
	}
	if want.TemplateID == "" {
		want.TemplateID = group.TemplateID
	}
	current, err := s.q.GetTemplateByID(ctx, want.TemplateID)
	if err == nil && (want.Revision == 0 || int(current.Revision) == want.Revision) {
		return groupVersion{template: current}, nil
	}
	if s.templates != nil {
		saved, savedErr := s.templates.SavedRevision(want.TemplateID, int32(want.Revision))
		if savedErr == nil {
			return groupVersion{template: saved, saved: true}, nil
		}
		if !errors.Is(savedErr, templates.ErrRevisionNotSaved) {
			return groupVersion{}, savedErr
		}
	}
	if target != nil {
		return groupVersion{}, fmt.Errorf("the files of template version %d are no longer available, cancel the rollout and start it again", want.Revision)
	}
	// Groups from before versions were saved can only use the current files.
	if current.ID != group.TemplateID {
		if current, err = s.q.GetTemplateByID(ctx, group.TemplateID); err != nil {
			return groupVersion{}, err
		}
	}
	return groupVersion{template: current}, nil
}

// ResolveProvisionForGroup returns the settings for the group's next server.
func (s *Service) ResolveProvisionForGroup(ctx context.Context, group db.ListServerGroupsForScalerRow) (ResolvedGroupProvision, error) {
	return s.resolveProvisionForTarget(ctx, group, nil)
}

func (s *Service) resolveProvisionForTarget(ctx context.Context, group db.ListServerGroupsForScalerRow, target *GroupTemplateRolloutTarget) (ResolvedGroupProvision, error) {
	version, err := s.resolveGroupVersion(ctx, group, target)
	if err != nil {
		return ResolvedGroupProvision{}, err
	}
	return s.resolveProvisionFromTemplate(ctx, version.template, string(group.Type), group.ServerConfig)
}

// provisionGroupServer brings the files of the version to the server's node and
// starts the installation.
func (s *Service) provisionGroupServer(ctx context.Context, created db.Server, version groupVersion) error {
	if s.templates == nil {
		return s.servers.StartProvision(ctx, created.ID)
	}
	templateID, revision := version.template.ID, version.template.Revision
	if !version.saved {
		_, _ = s.saveTemplateVersion(ctx, templateID)
		if svcErr := s.templates.EnsureSynced(ctx, templateID, created.NodeID, 0); svcErr != nil {
			return errors.New(svcErr.Message)
		}
		current, err := s.q.GetTemplateByID(ctx, templateID)
		if err != nil {
			return err
		}
		if current.Revision == revision {
			return s.servers.StartProvision(ctx, created.ID)
		}
		// The template was edited in the meantime, so use the saved files.
	}
	if svcErr := s.templates.EnsureRevisionOnNode(ctx, templateID, revision, created.NodeID); svcErr != nil {
		return errors.New(svcErr.Message)
	}
	id := templates.RevisionID(templateID, revision)
	return s.servers.StartProvisionFrom(ctx, created.ID, &id)
}

// adoptVersion records the version of a new server as the group's version when the
// group's recorded version could not be used and no older server is left.
func (s *Service) adoptVersion(ctx context.Context, group db.ListServerGroupsForScalerRow, version groupVersion) {
	target := GroupTemplateRolloutTarget{TemplateID: version.template.ID, Revision: int(version.template.Revision)}
	if deployedTarget(group.TemplateDeploy) == target {
		return
	}
	s.withGroupScalingLock(group.ID, func() {
		row, err := s.q.GetServerGroupByID(ctx, group.ID)
		if err != nil {
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.Rollout != nil || deploy.PendingRollout != nil {
			return
		}
		members, err := s.q.ListGroupServerSummaries(ctx, &group.ID)
		if err != nil {
			return
		}
		for _, member := range members {
			if member.ManagementType == db.ServerManagementTypeGROUP && IsServerStale(member, target) {
				return
			}
		}
		_ = s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
			ID: group.ID, TemplateDeploy: marshalTemplateDeploy(GroupTemplateDeploy{TemplateID: target.TemplateID, Revision: target.Revision, Refill: deploy.Refill}),
		})
	})
}

// saveTemplateVersion keeps the current files of a template, so that the group can
// go on using this version after the template is edited.
func (s *Service) saveTemplateVersion(ctx context.Context, templateID string) (int32, error) {
	if s.templates == nil {
		return 0, nil
	}
	saved, err := s.templates.SaveCurrentRevision(ctx, templateID)
	if err != nil {
		s.log.Warn("Failed to save a template version",
			"source", "groups", "templateId", templateID, "error", err)
		return 0, err
	}
	return saved.Revision, nil
}

// SaveDeployedVersions keeps the files of every version that groups run and that is
// still the current one of its template, and drops saved versions nobody runs.
func (s *Service) SaveDeployedVersions(ctx context.Context) {
	if s.templates == nil {
		return
	}
	groups, err := s.q.ListServerGroups(ctx, nil)
	if err != nil {
		return
	}
	done := map[string]bool{}
	defer func() {
		for _, templateID := range templates.IDsWithSavedRevisions() {
			s.templates.PruneRevisions(ctx, templateID)
		}
	}()
	for _, group := range groups {
		deployed := deployedTarget(group.TemplateDeploy)
		if ctx.Err() != nil {
			return
		}
		if done[group.TemplateID] || group.TemplateRevision == nil || group.TemplateFileCount == nil || *group.TemplateFileCount == 0 ||
			deployed.TemplateID != group.TemplateID || deployed.Revision != int(*group.TemplateRevision) {
			continue
		}
		done[group.TemplateID] = true
		_, _ = s.saveTemplateVersion(ctx, group.TemplateID)
	}
}
