package biosample

import (
	"context"
	"strings"
	"unicode"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes BioSample as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/biosample-cli/biosample"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// biosample:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone biosample binary (see cmd/biosample/main.go),
// so the binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the BioSample driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "biosample",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "biosample",
			Short:  "Read public NCBI BioSample biological sample records.",
			Long: `Read public NCBI BioSample biological sample records.

biosample reads from the NCBI BioSample database (26M+ records) over plain
HTTPS, shapes it into clean records, and prints output that pipes into the
rest of your tools. No API key required for up to 3 req/s; set NCBI_API_KEY
for higher limits.`,
			Site: "www.ncbi.nlm.nih.gov/biosample",
			Repo: "https://github.com/tamnd/biosample-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// search: full-text search across BioSample, returns Sample records.
	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Search NCBI BioSample and return sample records",
		Args:    []kit.Arg{{Name: "query", Help: "search terms", Variadic: true}}}, searchSamples)

	// sample: fetch a single BioSample record by numeric UID.
	kit.Handle(app, kit.OpMeta{Name: "sample", Group: "read", Single: true,
		Summary: "Fetch a BioSample record by numeric UID", URIType: "sample", Resolver: true,
		Args: []kit.Arg{{Name: "uid", Help: "BioSample numeric UID"}}}, getSample)

	// organism: search BioSample by organism name.
	kit.Handle(app, kit.OpMeta{Name: "organism", Group: "read", List: true,
		Summary: "Search BioSample records by organism name",
		Args:    []kit.Arg{{Name: "name", Help: "organism name", Variadic: true}}}, searchOrganism)
}

// newClient builds the BioSample client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	bcfg := DefaultConfig()
	if cfg.UserAgent != "" {
		bcfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		bcfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		bcfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		bcfg.Timeout = cfg.Timeout
	}
	return NewClientWithConfig(bcfg), nil
}

// --- inputs ---

type searchInput struct {
	Query  []string `kit:"arg,variadic" help:"search terms"`
	Limit  int      `kit:"flag,inherit" help:"max results"`
	Start  int      `kit:"flag" help:"result offset"`
	Client *Client  `kit:"inject"`
}

type sampleRef struct {
	UID    string  `kit:"arg" help:"BioSample numeric UID"`
	Client *Client `kit:"inject"`
}

type organismInput struct {
	Name   []string `kit:"arg,variadic" help:"organism name"`
	Limit  int      `kit:"flag,inherit" help:"max results"`
	Start  int      `kit:"flag" help:"result offset"`
	Client *Client  `kit:"inject"`
}

// --- handlers ---

func searchSamples(ctx context.Context, in searchInput, emit func(*Sample) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	samples, _, err := in.Client.SearchAndFetch(ctx, strings.Join(in.Query, " "), limit, in.Start)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range samples {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func getSample(ctx context.Context, in sampleRef, emit func(*Sample) error) error {
	uid := in.UID
	if !isDigits(uid) {
		return errs.Usage("biosample uid must be numeric, got %q", uid)
	}
	s, err := in.Client.GetSample(ctx, uid)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func searchOrganism(ctx context.Context, in organismInput, emit func(*Sample) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	name := strings.Join(in.Name, " ")
	q := name + "[organism]"
	samples, _, err := in.Client.SearchAndFetch(ctx, q, limit, in.Start)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range samples {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: pure string functions, no network ---

// Classify turns any accepted input into the canonical (type, id).
// All-digit strings are BioSample UIDs. Anything else is an error.
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty BioSample reference")
	}
	if !isDigits(input) {
		return "", "", errs.Usage("biosample reference must be a numeric UID, got %q", input)
	}
	return "sample", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "sample" {
		return "", errs.Usage("biosample has no resource type %q", uriType)
	}
	return "https://www.ncbi.nlm.nih.gov/biosample/" + id, nil
}

// --- helpers ---

// isDigits reports whether s is a non-empty string of ASCII digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// mapErr converts a library error into the kit error kind that carries the right
// exit code.
func mapErr(err error) error {
	return err
}
