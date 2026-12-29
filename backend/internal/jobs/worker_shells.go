// worker_shells.go registers River workers for template, plugin, and email
// job kinds. Domain logic is injected via WorkerDeps interfaces - there are
// no "not yet ported" production stubs.
package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"
)

// TemplateDomain is implemented by templates.JobDomain.
type TemplateDomain interface {
	SyncTemplate(ctx context.Context, args TemplateSyncArgs) error
	DeployTemplate(ctx context.Context, args TemplateDeployArgs) error
	RolloutGroupTemplate(ctx context.Context, args GroupTemplateRolloutArgs) error
}

// PluginDomain is implemented by plugins.Service (PrefetchPackage path).
type PluginDomain interface {
	PrefetchPlugin(ctx context.Context, args PluginPrefetchArgs) error
}

// EmailSender is implemented by the email service retry path.
type EmailSender interface {
	SendEmail(ctx context.Context, args EmailRetryArgs) error
}

// errDomainRequired is returned when a worker was registered without a domain.
func errDomainRequired(kind string) error {
	return fmt.Errorf("%s domain not configured", kind)
}

// TemplateSyncWorker ports the JobType.TEMPLATE_SYNC processor.
type TemplateSyncWorker struct {
	river.WorkerDefaults[TemplateSyncArgs]
	Domain TemplateDomain
}

func (w *TemplateSyncWorker) Timeout(*river.Job[TemplateSyncArgs]) time.Duration {
	return LongRunningJobTimeout
}

func (w *TemplateSyncWorker) Work(ctx context.Context, job *river.Job[TemplateSyncArgs]) error {
	if w.Domain == nil {
		return errDomainRequired("template")
	}
	return w.Domain.SyncTemplate(ctx, job.Args)
}

// TemplateDeployWorker ports the JobType.TEMPLATE_DEPLOY processor.
type TemplateDeployWorker struct {
	river.WorkerDefaults[TemplateDeployArgs]
	Domain TemplateDomain
}

func (w *TemplateDeployWorker) Timeout(*river.Job[TemplateDeployArgs]) time.Duration {
	return LongRunningJobTimeout
}

func (w *TemplateDeployWorker) Work(ctx context.Context, job *river.Job[TemplateDeployArgs]) error {
	if w.Domain == nil {
		return errDomainRequired("template")
	}
	return w.Domain.DeployTemplate(ctx, job.Args)
}

// GroupTemplateRolloutWorker ports the JobType.GROUP_TEMPLATE_ROLLOUT processor.
type GroupTemplateRolloutWorker struct {
	river.WorkerDefaults[GroupTemplateRolloutArgs]
	Domain TemplateDomain
}

func (w *GroupTemplateRolloutWorker) Timeout(*river.Job[GroupTemplateRolloutArgs]) time.Duration {
	return LongRunningJobTimeout
}

func (w *GroupTemplateRolloutWorker) Work(ctx context.Context, job *river.Job[GroupTemplateRolloutArgs]) error {
	if w.Domain == nil {
		return errDomainRequired("template")
	}
	args := job.Args
	args.LastAttempt = job.Attempt >= job.MaxAttempts
	return w.Domain.RolloutGroupTemplate(ctx, args)
}

// PluginPrefetchWorker ports the JobType.PLUGIN_PREFETCH processor.
type PluginPrefetchWorker struct {
	river.WorkerDefaults[PluginPrefetchArgs]
	Domain PluginDomain
}

func (w *PluginPrefetchWorker) Work(ctx context.Context, job *river.Job[PluginPrefetchArgs]) error {
	if w.Domain == nil {
		return errDomainRequired("plugin")
	}
	return w.Domain.PrefetchPlugin(ctx, job.Args)
}

// EmailRetryWorker retries outbound email sends.
type EmailRetryWorker struct {
	river.WorkerDefaults[EmailRetryArgs]
	Sender EmailSender
}

func (w *EmailRetryWorker) Work(ctx context.Context, job *river.Job[EmailRetryArgs]) error {
	if w.Sender == nil {
		return errDomainRequired("email")
	}
	return w.Sender.SendEmail(ctx, job.Args)
}
