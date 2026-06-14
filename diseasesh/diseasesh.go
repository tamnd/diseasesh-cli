// Package diseasesh is the library behind the diseasesh command line:
// the HTTP client, request shaping, and the typed data models for disease.sh.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
package diseasesh

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to disease.sh.
const DefaultUserAgent = "diseasesh-cli/0.1 (tamnd87@gmail.com)"

// Host is the site this client talks to.
const Host = "disease.sh"

// BaseURL is the root every request is built from.
const BaseURL = "https://disease.sh"

// Client talks to disease.sh over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int
	// BaseURL overrides the default API base URL. Used in tests.
	BaseURL string

	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 15 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		BaseURL:   BaseURL,
	}
}

// base returns the effective base URL for requests.
func (c *Client) base() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return BaseURL
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- API response shapes ---

type apiAll struct {
	Updated           int64   `json:"updated"`
	Cases             int     `json:"cases"`
	TodayCases        int     `json:"todayCases"`
	Deaths            int     `json:"deaths"`
	TodayDeaths       int     `json:"todayDeaths"`
	Recovered         int     `json:"recovered"`
	TodayRecovered    int     `json:"todayRecovered"`
	Active            int     `json:"active"`
	Critical          int     `json:"critical"`
	Population        int64   `json:"population"`
	AffectedCountries int     `json:"affectedCountries"`
	Tests             int64   `json:"tests"`
}

type apiCountry struct {
	Updated        int64  `json:"updated"`
	Country        string `json:"country"`
	Cases          int    `json:"cases"`
	TodayCases     int    `json:"todayCases"`
	Deaths         int    `json:"deaths"`
	TodayDeaths    int    `json:"todayDeaths"`
	Recovered      int    `json:"recovered"`
	TodayRecovered int    `json:"todayRecovered"`
	Active         int    `json:"active"`
	Population     int64  `json:"population"`
}

type apiContinent struct {
	Updated        int64  `json:"updated"`
	Continent      string `json:"continent"`
	Cases          int    `json:"cases"`
	TodayCases     int    `json:"todayCases"`
	Deaths         int    `json:"deaths"`
	TodayDeaths    int    `json:"todayDeaths"`
	Recovered      int    `json:"recovered"`
	TodayRecovered int    `json:"todayRecovered"`
	Active         int    `json:"active"`
	Population     int64  `json:"population"`
}

// --- Public methods ---

// Global returns global COVID-19 statistics.
func (c *Client) Global(ctx context.Context) (*Stats, error) {
	body, err := c.Get(ctx, c.base()+"/v3/covid-19/all")
	if err != nil {
		return nil, err
	}
	var r apiAll
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("decode global: %w", err)
	}
	return &Stats{
		Name:        "Global",
		Cases:       r.Cases,
		Deaths:      r.Deaths,
		Recovered:   r.Recovered,
		Active:      r.Active,
		TodayCases:  r.TodayCases,
		TodayDeaths: r.TodayDeaths,
		Population:  r.Population,
		Updated:     r.Updated,
	}, nil
}

// Countries returns COVID-19 stats for all countries, sorted by the given field.
// Valid sort values: cases, deaths, recovered, active, country.
func (c *Client) Countries(ctx context.Context, sort string, limit int) ([]*Stats, error) {
	if sort == "" {
		sort = "cases"
	}
	url := fmt.Sprintf("%s/v3/covid-19/countries?sort=%s", c.base(), sort)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw []apiCountry
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode countries: %w", err)
	}
	var out []*Stats
	for i, r := range raw {
		if limit > 0 && i >= limit {
			break
		}
		out = append(out, &Stats{
			Name:        r.Country,
			Cases:       r.Cases,
			Deaths:      r.Deaths,
			Recovered:   r.Recovered,
			Active:      r.Active,
			TodayCases:  r.TodayCases,
			TodayDeaths: r.TodayDeaths,
			Population:  r.Population,
			Updated:     r.Updated,
		})
	}
	return out, nil
}

// Country returns COVID-19 stats for a single country.
// The query can be a country name, ISO2, or ISO3 code.
func (c *Client) Country(ctx context.Context, query string) (*Stats, error) {
	url := fmt.Sprintf("%s/v3/covid-19/countries/%s?strict=true", c.base(), query)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var r apiCountry
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("decode country: %w", err)
	}
	return &Stats{
		Name:        r.Country,
		Cases:       r.Cases,
		Deaths:      r.Deaths,
		Recovered:   r.Recovered,
		Active:      r.Active,
		TodayCases:  r.TodayCases,
		TodayDeaths: r.TodayDeaths,
		Population:  r.Population,
		Updated:     r.Updated,
	}, nil
}

// Continents returns COVID-19 stats grouped by continent.
func (c *Client) Continents(ctx context.Context, sort string) ([]*Stats, error) {
	if sort == "" {
		sort = "cases"
	}
	url := fmt.Sprintf("%s/v3/covid-19/continents?sort=%s", c.base(), sort)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw []apiContinent
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode continents: %w", err)
	}
	var out []*Stats
	for _, r := range raw {
		out = append(out, &Stats{
			Name:        r.Continent,
			Cases:       r.Cases,
			Deaths:      r.Deaths,
			Recovered:   r.Recovered,
			Active:      r.Active,
			TodayCases:  r.TodayCases,
			TodayDeaths: r.TodayDeaths,
			Population:  r.Population,
			Updated:     r.Updated,
		})
	}
	return out, nil
}
