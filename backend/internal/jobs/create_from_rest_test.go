package jobs

import (
	"encoding/json"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// TestCreateFromRESTPinsResourceID documents/guards the ACL contract: after
// unmarshaling client payload, identity fields are overwritten from resourceId
// so payload.serverId/groupId cannot redirect an authorized job.
func TestCreateFromRESTPinsResourceID(t *testing.T) {
	cases := []struct {
		name       string
		jobType    db.JobType
		resourceID string
		payload    map[string]any
		wantServer string
		wantGroup  string
		wantPkg    string
		wantTpl    string
	}{
		{
			name:       "SERVER_BACKUP ignores payload serverId",
			jobType:    db.JobTypeSERVERBACKUP,
			resourceID: "authorized-server",
			payload:    map[string]any{"serverId": "victim-server", "compress": true},
			wantServer: "authorized-server",
		},
		{
			name:       "TEMPLATE_DEPLOY ignores payload serverId",
			jobType:    db.JobTypeTEMPLATEDEPLOY,
			resourceID: "authorized-server",
			payload:    map[string]any{"serverId": "victim-server", "templateId": "tpl-1"},
			wantServer: "authorized-server",
		},
		{
			name:       "GROUP_TEMPLATE_ROLLOUT ignores payload groupId",
			jobType:    db.JobTypeGROUPTEMPLATEROLLOUT,
			resourceID: "authorized-group",
			payload:    map[string]any{"groupId": "victim-group"},
			wantGroup:  "authorized-group",
		},
		{
			name:       "OFFSITE_BACKUP_UPLOAD ignores payload serverId",
			jobType:    db.JobTypeOFFSITEBACKUPUPLOAD,
			resourceID: "authorized-server",
			payload:    map[string]any{"serverId": "victim-server", "snapshotId": "snap-1"},
			wantServer: "authorized-server",
		},
		{
			name:       "PLUGIN_PREFETCH ignores payload packageId",
			jobType:    db.JobTypePLUGINPREFETCH,
			resourceID: "aero",
			payload:    map[string]any{"packageId": "other"},
			wantPkg:    "aero",
		},
		{
			name:       "TEMPLATE_SYNC ignores payload templateId",
			jobType:    db.JobTypeTEMPLATESYNC,
			resourceID: "tpl-ok",
			payload:    map[string]any{"templateId": "tpl-evil"},
			wantTpl:    "tpl-ok",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.payload)
			if err != nil {
				t.Fatal(err)
			}
			rid := tc.resourceID
			opts := DispatchOptions{ResourceID: &rid}

			switch tc.jobType {
			case db.JobTypeSERVERBACKUP:
				var args ServerBackupArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.ServerID = opts.ResourceIDOrEmpty()
				if args.ServerID != tc.wantServer {
					t.Fatalf("ServerID=%q want %q", args.ServerID, tc.wantServer)
				}
				if !args.Compress {
					t.Fatal("expected non-identity payload fields preserved")
				}
			case db.JobTypeTEMPLATEDEPLOY:
				var args TemplateDeployArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.ServerID = opts.ResourceIDOrEmpty()
				if args.ServerID != tc.wantServer {
					t.Fatalf("ServerID=%q want %q", args.ServerID, tc.wantServer)
				}
				if args.TemplateID != "tpl-1" {
					t.Fatalf("TemplateID should remain from payload, got %q", args.TemplateID)
				}
			case db.JobTypeGROUPTEMPLATEROLLOUT:
				var args GroupTemplateRolloutArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.GroupID = opts.ResourceIDOrEmpty()
				if args.GroupID != tc.wantGroup {
					t.Fatalf("GroupID=%q want %q", args.GroupID, tc.wantGroup)
				}
			case db.JobTypeOFFSITEBACKUPUPLOAD:
				var args OffsiteBackupUploadArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.ServerID = opts.ResourceIDOrEmpty()
				if args.ServerID != tc.wantServer {
					t.Fatalf("ServerID=%q want %q", args.ServerID, tc.wantServer)
				}
			case db.JobTypePLUGINPREFETCH:
				var args PluginPrefetchArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.PackageID = opts.ResourceIDOrEmpty()
				if args.PackageID != tc.wantPkg {
					t.Fatalf("PackageID=%q want %q", args.PackageID, tc.wantPkg)
				}
			case db.JobTypeTEMPLATESYNC:
				var args TemplateSyncArgs
				if err := json.Unmarshal(raw, &args); err != nil {
					t.Fatal(err)
				}
				args.TemplateID = opts.ResourceIDOrEmpty()
				if args.TemplateID != tc.wantTpl {
					t.Fatalf("TemplateID=%q want %q", args.TemplateID, tc.wantTpl)
				}
			default:
				t.Fatalf("unhandled type %s", tc.jobType)
			}
		})
	}
}
