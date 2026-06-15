package biosample

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring, which need no network. The client's HTTP behaviour is
// covered in biosample_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "biosample" {
		t.Errorf("Scheme = %q, want biosample", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "biosample" {
		t.Errorf("Identity.Binary = %q, want biosample", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"60760411", "sample", "60760411"},
		{"12345678", "sample", "12345678"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyInvalid(t *testing.T) {
	cases := []string{"SAMN45163671", "human cell line", "abc123", ""}
	for _, tc := range cases {
		_, _, err := Domain{}.Classify(tc)
		if err == nil {
			t.Errorf("Classify(%q) should return an error for non-numeric input", tc)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType, id, want string
	}{
		{"sample", "60760411", "https://www.ncbi.nlm.nih.gov/biosample/60760411"},
		{"sample", "12345678", "https://www.ncbi.nlm.nih.gov/biosample/12345678"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)",
				tc.uriType, tc.id, got, err, tc.want)
		}
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("page", "foo")
	if err == nil {
		t.Error("Locate with unknown type should return an error")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	s := &Sample{ID: "60760411", Accession: "SAMN45163671", Title: "HCT116 DMSO RNA-seq replicate 1"}
	u, err := h.Mint(s)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "biosample://sample/60760411"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("biosample", "12345678")
	if err != nil || got.String() != "biosample://sample/12345678" {
		t.Errorf("ResolveOn = (%q, %v), want biosample://sample/12345678", got.String(), err)
	}
}
