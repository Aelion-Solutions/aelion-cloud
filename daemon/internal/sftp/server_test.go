package sftp

import (
	"testing"
)

func TestAccountSyncAndAuth(t *testing.T) {
	s := &Server{accounts: make(map[string]Account)}
	hash := HashPassword("secret-pass")
	s.UpsertAccount(Account{
		Username:     "alice-node-acct",
		PasswordHash: hash,
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv1", Folder: "survival", Writable: true}},
	})

	acct, ok := s.Lookup("alice-node-acct", "secret-pass")
	if !ok || len(acct.Jails) != 1 || acct.Jails[0].ServerID != "srv1" {
		t.Fatalf("Lookup ok=%v jails=%v", ok, acct.Jails)
	}
	if _, ok := s.Lookup("alice-node-acct", "wrong"); ok {
		t.Fatal("expected bad password reject")
	}
	if _, ok := s.Lookup("missing", "secret-pass"); ok {
		t.Fatal("expected missing user reject")
	}

	s.UpsertAccount(Account{
		Username:     "alice-node-acct",
		PasswordHash: hash,
		Enabled:      false,
		Jails:        []Jail{{ServerID: "srv1", Folder: "survival", Writable: true}},
	})
	if _, ok := s.Lookup("alice-node-acct", "secret-pass"); ok {
		t.Fatal("expected disabled reject")
	}

	s.SyncAccounts([]Account{{
		Username:     "bob-node-acct",
		PasswordHash: HashPassword("x"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv2", Folder: "creative", Writable: false}},
	}})
	if _, ok := s.Lookup("alice-node-acct", "secret-pass"); ok {
		t.Fatal("sync should replace prior accounts")
	}
	acct, ok = s.Lookup("bob-node-acct", "x")
	if !ok || acct.Jails[0].ServerID != "srv2" || acct.Jails[0].Writable {
		t.Fatalf("after sync Lookup ok=%v jails=%v", ok, acct.Jails)
	}

	s.RevokeAccount("bob-node-acct")
	if _, ok := s.Lookup("bob-node-acct", "x"); ok {
		t.Fatal("expected revoke")
	}
}

func TestLookupRejectsEmptyJails(t *testing.T) {
	s := &Server{accounts: make(map[string]Account)}
	s.UpsertAccount(Account{
		Username: "empty", PasswordHash: HashPassword("x"), Enabled: true,
	})
	if _, ok := s.Lookup("empty", "x"); ok {
		t.Fatal("expected empty jails reject")
	}
}

func TestStatusReportsConfig(t *testing.T) {
	s := &Server{accounts: make(map[string]Account)}
	st := s.Status()
	if st.Port < 0 {
		t.Fatalf("port=%d", st.Port)
	}
}
