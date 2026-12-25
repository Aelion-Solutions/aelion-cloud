package softwareversions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errReadCloser) Close() error             { return nil }

func makeResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func withMockTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = fn
	t.Cleanup(func() { http.DefaultTransport = prev })
}

func TestListAllCatalogProviders(t *testing.T) {
	// Build >20 entries for each upstream so truncation caps are exercised too.
	paperVersions := make([]string, 0, 20)
	for i := 1; i <= 20; i++ {
		paperVersions = append(paperVersions, fmt.Sprintf(`"1.21.%d"`, i))
	}
	vanillaEntries := make([]string, 0, 25)
	vanillaEntries = append(vanillaEntries, `{"id":"24w14a","type":"snapshot"}`)
	for i := 24; i >= 1; i-- {
		vanillaEntries = append(vanillaEntries, fmt.Sprintf(`{"id":"1.%d.0","type":"release"}`, i))
	}
	fabricEntries := make([]string, 0, 25)
	fabricEntries = append(fabricEntries, `{"version":"1.22-rc1","stable":false}`)
	fabricEntries = append(fabricEntries, `{"version":"1.21.99"}`) // nil Stable treated as included
	for i := 23; i >= 1; i-- {
		fabricEntries = append(fabricEntries, fmt.Sprintf(`{"version":"1.%d.0","stable":true}`, i))
	}
	var forgeXML strings.Builder
	forgeXML.WriteString("<metadata><versioning><versions>")
	forgeXML.WriteString("<version>invalidwithoutdash</version>")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&forgeXML, "<version>1.%d.0-47.0.1</version>", i)
		fmt.Fprintf(&forgeXML, "<version>1.%d.0-47.0.2</version>", i)
	}
	forgeXML.WriteString("</versions></versioning></metadata>")

	bungeeHasLast := true
	withMockTransport(t, func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("User-Agent") != userAgent {
			return nil, fmt.Errorf("missing User-Agent: %q", req.Header.Get("User-Agent"))
		}
		switch req.URL.String() {
		case fillV3Base + "/projects/paper":
			return makeResp(200, `{"versions":[`+strings.Join(paperVersions, ",")+`]}`), nil
		case fillV3Base + "/projects/velocity":
			return makeResp(200, `{"versions":{"3.4":["3.4.0","3.3.0","3.2.0","3.1.0","3.0.0","2.9.0","2.8.0","2.7.0","2.6.0","2.5.0","2.4.0"]}}`), nil
		case "https://ci.md-5.net/job/BungeeCord/api/json?tree=lastSuccessfulBuild[number],builds[number]{0,10}":
			if bungeeHasLast {
				return makeResp(200, `{"lastSuccessfulBuild":{"number":1900},"builds":[{"number":1900},{"number":1899}]}`), nil
			}
			return makeResp(200, `{"lastSuccessfulBuild":{"number":0},"builds":[{"number":1898}]}`), nil
		case mojangManifest:
			return makeResp(200, `{"versions":[`+strings.Join(vanillaEntries, ",")+`]}`), nil
		case fabricMetaBase + "/versions/game":
			return makeResp(200, `[`+strings.Join(fabricEntries, ",")+`]`), nil
		case forgeMavenMeta:
			return makeResp(200, forgeXML.String()), nil
		default:
			return makeResp(404, "not found"), nil
		}
	})

	paper, err := List("PAPER")
	if err != nil || len(paper) != 15 || paper[0].Version != "1.21.20" || paper[0].Label != "Minecraft 1.21.20" {
		t.Fatalf("List(paper) = (len=%d, first=%+v, err=%v)", len(paper), paper[:minInt(1, len(paper))], err)
	}

	vel, err := List("velocity")
	if err != nil || len(vel) != 10 || vel[0].Version != "3.4.0" || vel[0].Label != "Velocity 3.4.0" {
		t.Fatalf("List(velocity) = (len=%d, err=%v)", len(vel), err)
	}

	bungee, err := List("bungeecord")
	if err != nil || len(bungee) != 3 || bungee[0].Label != "Latest (Build #1900)" || bungee[1].Version != "1900" {
		t.Fatalf("List(bungeecord) = (%+v, %v)", bungee, err)
	}
	bungeeHasLast = false
	bungeeNoLast, err := List("bungeecord")
	if err != nil || len(bungeeNoLast) != 2 || bungeeNoLast[0].Label != "Latest" {
		t.Fatalf("List(bungeecord no last) = (%+v, %v)", bungeeNoLast, err)
	}

	van, err := List("vanilla")
	if err != nil || len(van) != 20 || van[0].Version != "1.24.0" {
		t.Fatalf("List(vanilla) = (len=%d, err=%v)", len(van), err)
	}

	fab, err := List("fabric")
	if err != nil || len(fab) != 20 || fab[0].Version != "1.21.99" {
		t.Fatalf("List(fabric) = (len=%d, err=%v)", len(fab), err)
	}

	frg, err := List("forge")
	if err != nil || len(frg) != 20 || frg[0].Version != "1.25.0-47.0.2" || frg[0].Label != "Forge 1.25.0-47.0.2 (MC 1.25.0)" {
		t.Fatalf("List(forge) = (len=%d, first=%+v, err=%v)", len(frg), frg[:minInt(1, len(frg))], err)
	}
}

func TestListUpstreamErrorsAndGetJSONErrors(t *testing.T) {
	withMockTransport(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == forgeMavenMeta {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: errReadCloser{}}, nil
		}
		return makeResp(503, "unavailable"), nil
	})

	for _, sw := range []string{"paper", "velocity", "bungeecord", "vanilla", "fabric", "forge"} {
		if _, err := List(sw); err == nil {
			t.Fatalf("expected error for %s", sw)
		}
	}

	// Transport error path for forge and getJSON.
	withMockTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network down")
	})
	if _, err := List("forge"); err == nil {
		t.Fatal("expected forge network error")
	}
	var out map[string]any
	if err := getJSON("://bad-url", "", &out); err == nil {
		t.Fatal("expected request construction error for bad URL")
	}
	if err := getJSON("https://example.invalid/test", "", &out); err == nil {
		t.Fatal("expected transport error")
	}
}

func TestCachedListMissPopulateCorruptAndAdapter(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	calls := 0
	failUpstream := false
	withMockTransport(t, func(*http.Request) (*http.Response, error) {
		calls++
		if failUpstream {
			return makeResp(500, "err"), nil
		}
		return makeResp(200, `{"versions":["1.21.4","1.21.1"]}`), nil
	})

	ctx := context.Background()

	// Corrupt cached value falls through to upstream and refreshes cache.
	_ = mr.Set(catalogCacheKey("paper"), "{not-valid-json")
	got, err := CachedList(ctx, rdb, "paper")
	if err != nil || len(got) != 2 || calls != 1 {
		t.Fatalf("CachedList miss/corrupt = (%+v, %v, calls=%d)", got, err, calls)
	}

	// Second call hits Redis without calling upstream.
	got2, err := CachedList(ctx, rdb, "paper")
	if err != nil || len(got2) != 2 || calls != 1 {
		t.Fatalf("CachedList hit = (%+v, %v, calls=%d)", got2, err, calls)
	}

	// Unsupported software returns nil without error.
	unsupported, err := CachedList(ctx, rdb, "unsupported-sw")
	if err != nil || unsupported != nil {
		t.Fatalf("CachedList(unsupported) = (%v, %v)", unsupported, err)
	}

	// Adapter returns version strings for supported software, error for unsupported, and propagates upstream error.
	adapter := VersionCatalogAdapter{RDB: rdb}
	vers, err := adapter.Versions(ctx, "paper")
	if err != nil || len(vers) != 2 || vers[0] != "1.21.4" {
		t.Fatalf("adapter.Versions(paper) = (%v, %v)", vers, err)
	}
	if _, err := adapter.Versions(ctx, "unsupported-sw"); err == nil || !strings.Contains(err.Error(), "unsupported software") {
		t.Fatalf("expected unsupported error, got %v", err)
	}

	failUpstream = true
	if _, err := adapter.Versions(ctx, "velocity"); err == nil {
		t.Fatal("expected upstream error to propagate through adapter")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
