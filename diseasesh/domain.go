package diseasesh

import (
	"context"
	"regexp"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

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
			Short:  "COVID-19 and pandemic statistics from disease.sh.",
			Long: `A command line for disease.sh.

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

	// global: single global COVID-19 stats, no args.
	kit.Handle(app, kit.OpMeta{Name: "global", Group: "covid", Single: true,
		Summary: "Global COVID-19 statistics"}, getGlobal)

	// countries: list country stats.
	kit.Handle(app, kit.OpMeta{Name: "countries", Group: "covid", List: true,
		Summary: "List COVID-19 statistics by country", URIType: "country"},
		listCountries)

	// country: single country stats.
	kit.Handle(app, kit.OpMeta{Name: "country", Group: "covid", Single: true,
		Summary: "COVID-19 statistics for one country", URIType: "country", Resolver: true,
		Args: []kit.Arg{{Name: "country", Help: "country name or 2-letter code"}}},
		getCountry)

	// vaccines: list vaccine coverage by country.
	kit.Handle(app, kit.OpMeta{Name: "vaccines", Group: "covid", List: true,
		Summary: "Vaccine coverage by country", URIType: "country"},
		listVaccines)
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

// --- inputs ---

type globalIn struct {
	Client *Client `kit:"inject"`
}

type countriesIn struct {
	Sort   string  `kit:"flag" help:"sort by cases|deaths|recovered" default:"cases"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type countryIn struct {
	Country string  `kit:"arg" help:"country name or 2-letter code"`
	Client  *Client `kit:"inject"`
}

type vaccinesIn struct {
	Limit    int     `kit:"flag,inherit" help:"max results" default:"20"`
	Lastdays int     `kit:"flag" help:"number of days of history" default:"7"`
	Client   *Client `kit:"inject"`
}

// --- handlers ---

func getGlobal(ctx context.Context, in globalIn, emit func(*GlobalStats) error) error {
	g, err := in.Client.GetGlobal(ctx)
	if err != nil {
		return err
	}
	return emit(g)
}

func listCountries(ctx context.Context, in countriesIn, emit func(*CountryStats) error) error {
	sort := in.Sort
	if sort == "" {
		sort = "cases"
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	countries, err := in.Client.ListCountries(ctx, sort, limit)
	if err != nil {
		return err
	}
	for _, c := range countries {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func getCountry(ctx context.Context, in countryIn, emit func(*CountryStats) error) error {
	c, err := in.Client.GetCountry(ctx, in.Country)
	if err != nil {
		return err
	}
	return emit(c)
}

func listVaccines(ctx context.Context, in vaccinesIn, emit func(*VaccineCoverage) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	lastdays := in.Lastdays
	if lastdays <= 0 {
		lastdays = 7
	}
	vaccines, err := in.Client.ListVaccines(ctx, limit, lastdays)
	if err != nil {
		return err
	}
	for _, v := range vaccines {
		if err := emit(v); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: URI-native string functions, pure and network-free ---

var countryCodeRE = regexp.MustCompile(`^[A-Z]{2}$`)

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty reference")
	}
	if countryCodeRE.MatchString(input) {
		return "country_code", input, nil
	}
	return "country", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "country", "country_code":
		return "https://disease.sh/v3/covid-19/countries/" + id, nil
	default:
		return "", errs.Usage("diseasesh has no resource type %q", uriType)
	}
}
