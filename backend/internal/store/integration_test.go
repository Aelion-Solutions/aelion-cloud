//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestMigrationsUpAndDown(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()

	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if err := jobs.MigrateRiver(ctx, st.Pool); err != nil {
		t.Fatalf("migrate river: %v", err)
	}
	if err := st.MigrateDown(ctx); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
}

func TestCoreQueriesRoundTrip(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()

	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := jobs.MigrateRiver(ctx, st.Pool); err != nil {
		t.Fatalf("migrate river: %v", err)
	}

	rolesSvc := roles.NewService(st)
	if err := rolesSvc.SeedPermissions(ctx); err != nil {
		t.Fatalf("seed permissions: %v", err)
	}
	if err := rolesSvc.Initialize(ctx); err != nil {
		t.Fatalf("initialize roles: %v", err)
	}

	q := st.Queries
	if err := q.EnsureSetupState(ctx); err != nil {
		t.Fatalf("ensure setup state: %v", err)
	}

	adminRole, err := q.GetRoleBySlug(ctx, "admin")
	if err != nil {
		t.Fatalf("admin role: %v", err)
	}

	userID := store.NewID()
	user, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           userID,
		Username:     "storetest",
		Email:        "store@test.local",
		PasswordHash: "hash",
		RoleID:       &adminRole.ID,
		Permissions:  common.StringsToJSON([]string{"*"}),
		IsActive:     true,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	gotUser, err := q.GetUserByID(ctx, user.ID)
	if err != nil || gotUser.Username != "storetest" {
		t.Fatalf("get user: %v %+v", err, gotUser)
	}

	nodeID := store.NewID()
	if _, err := q.CreateNode(ctx, db.CreateNodeParams{
		ID: nodeID, Name: "node-a", Hostname: "node-a", Tags: []byte("[]"),
	}); err != nil {
		t.Fatalf("create node: %v", err)
	}
	if err := q.CreateNodeResources(ctx, db.CreateNodeResourcesParams{
		ID: nodeID + "-res", NodeID: nodeID,
		TotalCpuCores: 4, TotalMemoryMb: 8192, TotalDiskMb: 102400,
		CpuWarningThreshold: 80, MemoryWarningThreshold: 80, DiskWarningThreshold: 80,
	}); err != nil {
		t.Fatalf("create node resources: %v", err)
	}
	if err := q.CreateNodeSecurity(ctx, db.CreateNodeSecurityParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		t.Fatalf("create node security: %v", err)
	}
	if err := q.CreateNodeConfig(ctx, db.CreateNodeConfigParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		t.Fatalf("create node config: %v", err)
	}

	serverID := store.NewID()
	server, err := q.CreateServer(ctx, db.CreateServerParams{
		ID: serverID, Name: "srv", NodeID: nodeID, Port: 25565,
		Memory: 1024, Software: db.ServerSoftwarePAPER, Version: "1.21.4",
		ManagementType: db.ServerManagementTypeSTANDALONE,
		JvmArgs:        []byte("[]"), ServerArgs: []byte("[]"), Environment: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	gotServer, err := q.GetServerByID(ctx, server.ID)
	if err != nil || gotServer.Name != "srv" {
		t.Fatalf("get server: %v", err)
	}

	tplID := store.NewID()
	tpl, err := q.CreateTemplate(ctx, db.CreateTemplateParams{
		ID: tplID, Name: "lobby", Category: db.TemplateCategoryLOBBY,
		ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4",
		DefaultConfig: []byte("{}"), DefaultRam: 1024, AllowedNodeIds: []byte("[]"),
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	if _, err := q.GetTemplateByID(ctx, tpl.ID); err != nil {
		t.Fatalf("get template: %v", err)
	}

	groupID := store.NewID()
	group, err := q.InsertServerGroup(ctx, db.InsertServerGroupParams{
		ID: groupID, Name: "group-a", Type: db.ServerTypeGAME, TemplateID: tpl.ID,
		TemplateDeploy: []byte("{}"), Scaling: []byte(`{"enabled":false}`),
		ServerConfig: []byte("{}"), NodeSelector: []byte("{}"),
		PlayerDistribution:   db.PlayerDistributionStrategyBALANCE,
		StaticTemplatePolicy: db.StaticTemplatePolicyNONE,
		Status:               db.GroupStatusACTIVE,
	})
	if err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if _, err := q.GetServerGroupByID(ctx, group.ID); err != nil {
		t.Fatalf("get group: %v", err)
	}

	jobID := store.NewID()
	createdBy := userID
	job, err := q.CreateJob(ctx, db.CreateJobParams{
		ID: jobID, Type: db.JobTypeSYSTEMCLEANUP, Priority: 0, Payload: []byte(`{}`),
		MaxAttempts: 3, CreatedBy: &createdBy,
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if err := q.UpdateJobProgress(ctx, db.UpdateJobProgressParams{ID: job.ID, Progress: 42}); err != nil {
		t.Fatalf("update job progress: %v", err)
	}
	gotJob, err := q.GetJobByID(ctx, job.ID)
	if err != nil || gotJob.Progress != 42 {
		t.Fatalf("get job: %+v err=%v", gotJob, err)
	}

	// Verify pgx/v5 custom enum-array encoding registered via AfterConnect + Migrate.
	if _, err := q.ListAccessibleServerIDs(ctx, db.ListAccessibleServerIDsParams{
		UserID: &user.ID,
		Levels: []db.ServerAccessLevel{
			db.ServerAccessLevelVIEWER,
			db.ServerAccessLevelOPERATOR,
			db.ServerAccessLevelOWNER,
		},
	}); err != nil {
		t.Fatalf("list accessible server ids (server_access_level[]): %v", err)
	}
	if _, err := q.ListAccessibleGroupIDs(ctx, db.ListAccessibleGroupIDsParams{
		UserID: user.ID,
		Levels: []db.ServerAccessLevel{
			db.ServerAccessLevelVIEWER,
			db.ServerAccessLevelOPERATOR,
			db.ServerAccessLevelOWNER,
		},
	}); err != nil {
		t.Fatalf("list accessible group ids (server_access_level[]): %v", err)
	}
	jobCount, err := q.CountJobs(ctx, db.CountJobsParams{
		Types:    []db.JobType{db.JobTypeSYSTEMCLEANUP},
		Statuses: []db.JobStatus{db.JobStatusPENDING},
	})
	if err != nil {
		t.Fatalf("count jobs (job_type[], job_status[]): %v", err)
	}
	if jobCount == 0 {
		t.Fatalf("expected seeded cleanup job in filtered count")
	}

	if _, err := q.UpsertSetting(ctx, db.UpsertSettingParams{
		ID: store.NewID(), Key: "branding.siteName", Value: "Test", Type: "string", Category: "branding",
	}); err != nil {
		t.Fatalf("upsert setting: %v", err)
	}
	setting, err := q.GetSetting(ctx, "branding.siteName")
	if err != nil || setting.Value != "Test" {
		t.Fatalf("get setting: %v", err)
	}
}
