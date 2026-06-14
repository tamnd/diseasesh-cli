package diseasesh

import (
	"context"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// Stats is the shared output type for global, country, and continent records.
type Stats struct {
	Name        string `kit:"id" json:"name"`
	Cases       int    `json:"cases"`
	Deaths      int    `json:"deaths"`
	Recovered   int    `json:"recovered"`
	Active      int    `json:"active"`
	TodayCases  int    `json:"today_cases"`
	TodayDeaths int    `json:"today_deaths"`
	Population  int64  `json:"population"`
	Updated     int64  `json:"updated"`
}

// domain.go exposes diseasesh as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/diseasesh-cli/diseasesh"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// diseasesh:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone diseasesh binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the diseasesh driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "diseasesh",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "diseasesh",
			Short:  "A command-line tool for COVID-19 statistics from disease.sh.",
			Long: `A command-line tool for COVID-19 statistics from disease.sh.

diseasesh reads public disease.sh data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/diseasesh-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "global",
		Group:   "read",
		Single:  true,
		Summary: "Get global COVID-19 statistics",
		URIType: "stats",
	}, getGlobal)

	kit.Handle(app, kit.OpMeta{
		Name:    "countries",
		Group:   "read",
		List:    true,
		Summary: "List COVID-19 stats for all countries",
		URIType: "stats",
	}, listCountries)

	kit.Handle(app, kit.OpMeta{
		Name:    "country",
		Group:   "read",
		Single:  true,
		Summary: "Get COVID-19 stats for a single country",
		URIType: "stats",
		Resolver: true,
		Args:    []kit.Arg{{Name: "country", Help: "country name, ISO2, or ISO3 (e.g. US, USA, Germany)"}},
	}, getCountry)

	kit.Handle(app, kit.OpMeta{
		Name:    "continents",
		Group:   "read",
		List:    true,
		Summary: "List COVID-19 stats by continent",
		URIType: "stats",
	}, listContinents)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- input types ---

type globalIn struct {
	Client *Client `kit:"inject"`
}

type countriesIn struct {
	Sort   string  `kit:"flag" help:"sort by: cases, deaths, recovered, active, country" default:"cases"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type countryIn struct {
	Country string  `kit:"arg" help:"country name, ISO2, or ISO3 (e.g. US, USA, Germany)"`
	Client  *Client `kit:"inject"`
}

type continentsIn struct {
	Sort   string  `kit:"flag" help:"sort by field" default:"cases"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getGlobal(ctx context.Context, in globalIn, emit func(*Stats) error) error {
	s, err := in.Client.Global(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func listCountries(ctx context.Context, in countriesIn, emit func(*Stats) error) error {
	items, err := in.Client.Countries(ctx, in.Sort, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range items {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func getCountry(ctx context.Context, in countryIn, emit func(*Stats) error) error {
	s, err := in.Client.Country(ctx, in.Country)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func listContinents(ctx context.Context, in continentsIn, emit func(*Stats) error) error {
	items, err := in.Client.Continents(ctx, in.Sort)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range items {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// --- URI driver (Classify / Locate) ---

// Classify turns a country name or code into a (type, id) pair.
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty diseasesh reference")
	}
	return "stats", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "stats":
		if id == "global" {
			return BaseURL + "/v3/covid-19/all", nil
		}
		return BaseURL + "/v3/covid-19/countries/" + id, nil
	default:
		return "", errs.Usage("diseasesh has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the kit error kind with the right exit code.
func mapErr(err error) error {
	return err
}
