package rpc

import (
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func protoJails(req *types.UpsertSftpAccountRequest) []sftpsvc.Jail {
	jails := make([]sftpsvc.Jail, 0, len(req.GetJails())+1)
	for _, j := range req.GetJails() {
		if j == nil || j.GetServerId() == "" || j.GetFolder() == "" {
			continue
		}
		if paths.ValidateResourceID(j.GetServerId()) != nil {
			continue
		}
		jails = append(jails, sftpsvc.Jail{
			ServerID: j.GetServerId(),
			Folder:   j.GetFolder(),
			Writable: j.GetWritable(),
		})
	}
	legacyID := req.GetServerId() //nolint:staticcheck // SA1019: accept legacy single-server accounts
	if len(jails) == 0 && legacyID != "" && paths.ValidateResourceID(legacyID) == nil {
		jails = append(jails, sftpsvc.Jail{ServerID: legacyID, Folder: legacyID, Writable: true})
	}
	return jails
}

func handleUpsertSftpAccount(ev *services.ControlEvent_UpsertSftpAccount, respond respondFn) {
	req := ev.UpsertSftpAccount
	if req == nil || req.GetUsername() == "" {
		respond(false, "username required", nil)
		return
	}
	jails := protoJails(req)
	if len(jails) == 0 {
		respond(false, "jails required", nil)
		return
	}
	sftpsvc.Default.UpsertAccount(sftpsvc.Account{
		Username:     req.GetUsername(),
		PasswordHash: req.GetPasswordHash(),
		Enabled:      req.GetEnabled(),
		Jails:        jails,
	})
	respond(true, "", nil)
}

func handleRevokeSftpAccount(ev *services.ControlEvent_RevokeSftpAccount, respond respondFn) {
	req := ev.RevokeSftpAccount
	if req == nil || req.GetUsername() == "" {
		respond(false, "username required", nil)
		return
	}
	sftpsvc.Default.RevokeAccount(req.GetUsername())
	respond(true, "", nil)
}

func handleSyncSftpAccounts(ev *services.ControlEvent_SyncSftpAccounts, respond respondFn) {
	req := ev.SyncSftpAccounts
	accounts := make([]sftpsvc.Account, 0, len(req.GetAccounts()))
	for _, a := range req.GetAccounts() {
		if a == nil || a.GetUsername() == "" {
			continue
		}
		jails := protoJails(a)
		if len(jails) == 0 {
			continue
		}
		accounts = append(accounts, sftpsvc.Account{
			Username:     a.GetUsername(),
			PasswordHash: a.GetPasswordHash(),
			Enabled:      a.GetEnabled(),
			Jails:        jails,
		})
	}
	sftpsvc.Default.SyncAccounts(accounts)
	respond(true, "", nil)
}
