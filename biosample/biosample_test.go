package biosample

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// mockSearchBody returns a minimal esearch JSON response with the given UIDs.
func mockSearchBody(count int, ids []string) []byte {
	b, _ := json.Marshal(map[string]any{
		"esearchresult": map[string]any{
			"count":  fmt.Sprintf("%d", count),
			"idlist": ids,
		},
	})
	return b
}

// mockSummaryBody returns a minimal esummary JSON response for the given UID.
func mockSummaryBody(uid string) []byte {
	rec := map[string]any{
		"uid":             uid,
		"accession":       "SAMN45163671",
		"title":           "HCT116 DMSO RNA-seq replicate 1",
		"organism":        "Homo sapiens",
		"taxid":           "9606",
		"publicationdate": "2025/01/01",
		"submissiondate":  "2024/12/01",
		"updatedate":      "2024/12/01",
		"status":          "live",
		"submitter": map[string]any{
			"department":   "",
			"organization": "Broad Institute",
		},
	}
	result := map[string]any{
		"uids": []string{uid},
		uid:    rec,
	}
	b, _ := json.Marshal(map[string]any{"result": result})
	return b
}

func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	cfg.Timeout = 5 * time.Second
	return NewClientWithConfig(cfg)
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 5
	c.cfg.Retries = 5
	c.cfg.Rate = 0

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/esearch.fcgi" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if db := r.URL.Query().Get("db"); db != "biosample" {
			t.Errorf("db = %q, want biosample", db)
		}
		_, _ = w.Write(mockSearchBody(26428946, []string{"60760411", "60760410", "60760409"}))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	ids, count, err := c.Search(context.Background(), "human cell line", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if count != 26428946 {
		t.Errorf("count = %d, want 26428946", count)
	}
	if len(ids) != 3 {
		t.Errorf("len(ids) = %d, want 3", len(ids))
	}
	if ids[0] != "60760411" {
		t.Errorf("ids[0] = %q, want 60760411", ids[0])
	}
}

func TestFetchSamples(t *testing.T) {
	const uid = "60760411"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/esummary.fcgi" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if db := r.URL.Query().Get("db"); db != "biosample" {
			t.Errorf("db = %q, want biosample", db)
		}
		_, _ = w.Write(mockSummaryBody(uid))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	samples, err := c.FetchSamples(context.Background(), []string{uid})
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1 {
		t.Fatalf("len(samples) = %d, want 1", len(samples))
	}
	s := samples[0]
	if s.ID != uid {
		t.Errorf("ID = %q, want %q", s.ID, uid)
	}
	if s.Accession != "SAMN45163671" {
		t.Errorf("Accession = %q, want SAMN45163671", s.Accession)
	}
	if s.Title != "HCT116 DMSO RNA-seq replicate 1" {
		t.Errorf("Title = %q", s.Title)
	}
	if s.Organism != "Homo sapiens" {
		t.Errorf("Organism = %q, want Homo sapiens", s.Organism)
	}
	if s.TaxID != "9606" {
		t.Errorf("TaxID = %q, want 9606", s.TaxID)
	}
	if s.Organization != "Broad Institute" {
		t.Errorf("Organization = %q, want Broad Institute", s.Organization)
	}
	if s.Status != "live" {
		t.Errorf("Status = %q, want live", s.Status)
	}
}

func TestGetSample(t *testing.T) {
	const uid = "60760411"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(mockSummaryBody(uid))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	s, err := c.GetSample(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != uid {
		t.Errorf("ID = %q, want %q", s.ID, uid)
	}
}

func TestSearchByOrganism(t *testing.T) {
	const uid = "60760411"
	var reqCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount++
		switch r.URL.Path {
		case "/esearch.fcgi":
			q := r.URL.Query().Get("term")
			if !containsStr(q, "[organism]") {
				t.Errorf("organism search term %q missing [organism] qualifier", q)
			}
			_, _ = w.Write(mockSearchBody(1, []string{uid}))
		case "/esummary.fcgi":
			_, _ = w.Write(mockSummaryBody(uid))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := newTestClient(srv)
	samples, count, err := c.SearchAndFetch(context.Background(), "Homo sapiens[organism]", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
	if len(samples) != 1 {
		t.Fatalf("len(samples) = %d, want 1", len(samples))
	}
	if samples[0].ID != uid {
		t.Errorf("ID = %q, want %q", samples[0].ID, uid)
	}
	if reqCount != 2 {
		t.Errorf("server requests = %d, want 2 (search + summary)", reqCount)
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && stringContains(s, sub))
}

func stringContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
