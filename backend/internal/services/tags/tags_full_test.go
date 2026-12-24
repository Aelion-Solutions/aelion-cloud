package tags

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanTagStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type tagRow struct{ scan func(...any) error }

func (r tagRow) Scan(dest ...any) error { return r.scan(dest...) }

type tagRows struct {
	items []db.Tag
	idx   int
}

func (r *tagRows) Close()                                       {}
func (r *tagRows) Err() error                                   { return nil }
func (r *tagRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *tagRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *tagRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *tagRows) Scan(dest ...any) error { return scanTagStruct(r.items[r.idx-1], dest) }
func (r *tagRows) Values() ([]any, error) { return nil, nil }
func (r *tagRows) RawValues() [][]byte    { return nil }
func (r *tagRows) Conn() *pgx.Conn        { return nil }

type tagStubDB struct {
	tagsByID     map[string]db.Tag
	nameConflict string
	hasServer    bool
	hasGroup     bool
	countMatch   int64
}

func (d *tagStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "DeleteTag") && len(args) > 0 {
		delete(d.tagsByID, args[0].(string))
	}
	return pgconn.CommandTag{}, nil
}

func (d *tagStubDB) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	items := make([]db.Tag, 0, len(d.tagsByID))
	for _, t := range d.tagsByID {
		items = append(items, t)
	}
	return &tagRows{items: items}, nil
}

func (d *tagStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetTagByID"):
		t, ok := d.tagsByID[strArg]
		if !ok {
			return tagRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tagRow{scan: func(dest ...any) error { return scanTagStruct(t, dest) }}
	case strings.Contains(sql, "FindTagIDByNameLower"):
		if d.nameConflict == "" {
			return tagRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tagRow{scan: func(dest ...any) error { *dest[0].(*string) = d.nameConflict; return nil }}
	case strings.Contains(sql, "InsertTag"):
		row := db.Tag{ID: args[0].(string), Name: args[1].(string), Color: args[2].(string), Description: args[3].(*string), CreatedAt: time.Now(), UpdatedAt: time.Now()}
		d.tagsByID[row.ID] = row
		return tagRow{scan: func(dest ...any) error { return scanTagStruct(row, dest) }}
	case strings.Contains(sql, "UpdateTag"):
		var id string
		for _, a := range args {
			if s, ok := a.(string); ok {
				if _, exists := d.tagsByID[s]; exists {
					id = s
					break
				}
			}
		}
		row := d.tagsByID[id]
		return tagRow{scan: func(dest ...any) error { return scanTagStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		if !d.hasServer {
			return tagRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tagRow{scan: func(dest ...any) error { return scanTagStruct(db.Server{ID: strArg}, dest) }}
	case strings.Contains(sql, "GetServerGroupByID"):
		if !d.hasGroup {
			return tagRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tagRow{scan: func(dest ...any) error { return scanTagStruct(db.GetServerGroupByIDRow{ID: strArg}, dest) }}
	case strings.Contains(sql, "CountTagsByIDs"):
		return tagRow{scan: func(dest ...any) error { *dest[0].(*int64) = d.countMatch; return nil }}
	default:
		return tagRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestTagsServiceCRUDAndAssignments(t *testing.T) {
	stub := &tagStubDB{tagsByID: map[string]db.Tag{}, hasServer: true, hasGroup: true, countMatch: 1}
	svc := NewService(&store.Store{Queries: db.New(stub)})
	ctx := context.Background()

	// Create validation & conflict & success
	if _, err := svc.Create(ctx, CreateInput{Name: "   ", Color: "#ff0000"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty name: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "prod", Color: "red"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("bad color: %+v", err)
	}
	desc := "  Production  "
	created, svcErr := svc.Create(ctx, CreateInput{Name: " Prod ", Color: "#AAbbCC", Description: &desc})
	if svcErr != nil || created.Name != "Prod" || created.Color != "#aabbcc" {
		t.Fatalf("Create: %+v err=%+v", created, svcErr)
	}
	stub.nameConflict = created.ID
	if _, err := svc.Create(ctx, CreateInput{Name: "prod", Color: "#112233"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("duplicate tag: %+v", err)
	}
	stub.nameConflict = ""

	// List & Get
	if list, err := svc.List(ctx); err != nil || len(list) != 1 {
		t.Fatalf("List: %+v err=%v", list, err)
	}
	if got, err := svc.Get(ctx, created.ID); err != nil || got.ID != created.ID {
		t.Fatalf("Get: %+v err=%+v", got, err)
	}
	if _, err := svc.Get(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Get missing: %+v", err)
	}

	// Update
	newName := "Staging"
	newColor := "#112233"
	newDesc := "Stage"
	if _, err := svc.Update(ctx, "missing", UpdateInput{Name: &newName}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Update missing: %+v", err)
	}
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Name: &newName, Color: &newColor, Description: &newDesc}); err != nil {
		t.Fatalf("Update valid: %+v", err)
	}

	// Server & Group assignments
	if list, err := svc.SetForServer(ctx, "srv-1", []string{created.ID, " ", created.ID}); err != nil || len(list) != 1 {
		t.Fatalf("SetForServer: %+v err=%+v", list, err)
	}
	if list, err := svc.SetForGroup(ctx, "grp-1", []string{created.ID}); err != nil || len(list) != 1 {
		t.Fatalf("SetForGroup: %+v err=%+v", list, err)
	}
	stub.countMatch = 0
	if _, err := svc.SetForServer(ctx, "srv-1", []string{"nonexistent"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing tag id: %+v", err)
	}
	stub.hasServer = false
	if _, err := svc.ListForServer(ctx, "srv-missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ListForServer missing: %+v", err)
	}
	stub.hasGroup = false
	if _, err := svc.ListForGroup(ctx, "grp-missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ListForGroup missing: %+v", err)
	}

	// Delete
	if err := svc.Delete(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Delete missing: %+v", err)
	}
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete valid: %+v", err)
	}
}
