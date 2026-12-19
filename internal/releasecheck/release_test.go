package releasecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReleaseVersionComparison(t *testing.T) {
	for _, v := range []struct {
		release, current string
		newer            bool
	}{
		{"v3.1", "3.0", true}, {"v3.10", "3.9", true}, {"v3.1", "3.1-test.1", true},
		{"v3.0.0", "3.0", false}, {"v3.1.0", "3.1", false}, {"v3.0.1", "3.1", false},
		{"v3.0.1", "3.0.0", true}, {"v3.10.0", "3.9.9", true}, {"v3.0.1", "3.0.1-test.1", true},
		{"v3.0.0", "3.0.1-test.1", false}, {"v3.0.1", "3.0.1", false}, {"v2.9.9", "3.0.0", false},
		{"v3.0.2-preview.1", "3.0.1", false}, {"https://other.example", "3.0.0", false}, {"v3.0.1", "unknown", false},
	} {
		if Newer(v.release, v.current) != v.newer {
			t.Fatalf("%s vs %s", v.release, v.current)
		}
	}
}

func TestTwoPartReleaseTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v3.2","draft":false,"prerelease":false}`))
	}))
	defer srv.Close()
	release, newer, err := Check(context.Background(), srv.Client(), srv.URL, "3.1")
	if err != nil || !newer || release.URL() != Repository+"/releases/tag/v3.2" {
		t.Fatalf("two-part version failed: %+v %v", release, err)
	}
}

func TestReleaseCheckDoesNotUseUpstreamOrAccountCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("music account credentials sent to update service")
		}
		w.Write([]byte(`{"tag_name":"v3.0.2","draft":false,"prerelease":false,"body":"update notes"}`))
	}))
	defer srv.Close()
	r, newer, err := Check(context.Background(), srv.Client(), srv.URL, "3.0.1")
	if err != nil || !newer || r.URL() != Repository+"/releases/tag/v3.0.2" {
		t.Fatalf("release: %+v %v", r, err)
	}
	if Endpoint != "https://api.github.com/repos/zhongqing0322/little-whale-player/releases/latest" {
		t.Fatal("wrong update repository")
	}
}

func TestReleaseCheckRejectsInvalidResponseAndRateLimit(t *testing.T) {
	for _, body := range []string{`{"tag_name":"../../evil"}`, `{"tag_name":"v3.0.2","draft":true}`, `{"tag_name":"v3.0.2-preview.1","prerelease":true}`, `invalid json`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		_, _, err := Check(context.Background(), srv.Client(), srv.URL, "3.0.1")
		srv.Close()
		if err == nil {
			t.Fatal("invalid release accepted")
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	if _, _, err := Check(context.Background(), srv.Client(), srv.URL, "3.0.1"); err == nil {
		t.Fatal("rate limit ignored")
	}
}
