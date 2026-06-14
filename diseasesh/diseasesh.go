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

// DefaultUserAgent identifies the client to disease.sh. A real, honest
// User-Agent is both polite and the thing most likely to keep you unblocked.
const DefaultUserAgent = "diseasesh/dev (+https://github.com/tamnd/diseasesh-cli)"

// Host is the site this client talks to.
const Host = "disease.sh"

// Config holds all knobs for the Client constructor.
type Config struct {
	BaseURL string
	Rate    time.Duration
	Retries int
	Timeout time.Duration
}

// DefaultConfig returns sensible defaults for the disease.sh API.
func DefaultConfig() Config {
	return Config{
		BaseURL: "https://disease.sh",
		Rate:    0,
		Retries: 3,
		Timeout: 15 * time.Second,
	}
}

// Client talks to disease.sh over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	BaseURL   string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with the default config.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		UserAgent: DefaultUserAgent,
		BaseURL:   cfg.BaseURL,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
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

// --- Output types ---

// GlobalStats holds global COVID-19 totals.
type GlobalStats struct {
	Cases       int `json:"cases"`
	Deaths      int `json:"deaths"`
	Recovered   int `json:"recovered"`
	Active      int `json:"active"`
	Critical    int `json:"critical"`
	TodayCases  int `json:"today_cases"`
	TodayDeaths int `json:"today_deaths"`
}

// CountryStats holds COVID-19 stats for a single country.
type CountryStats struct {
	Country         string `kit:"id" json:"country"`
	Cases           int    `json:"cases"`
	Deaths          int    `json:"deaths"`
	Recovered       int    `json:"recovered"`
	Active          int    `json:"active"`
	TodayCases      int    `json:"today_cases"`
	Critical        int    `json:"critical"`
	CasesPerMillion int    `json:"cases_per_million"`
	Continent       string `json:"continent"`
}

// StateStats holds COVID-19 stats for a single US state.
type StateStats struct {
	State       string `kit:"id" json:"state"`
	Cases       int    `json:"cases"`
	Deaths      int    `json:"deaths"`
	Active      int    `json:"active"`
	TodayCases  int    `json:"today_cases"`
	TodayDeaths int    `json:"today_deaths"`
}

// VaccineCoverage holds the latest vaccine coverage data for a country.
type VaccineCoverage struct {
	Country     string `kit:"id" json:"country"`
	LatestCount int    `json:"latest_count"`
	LatestDate  string `json:"latest_date"`
}

// --- Wire types (API JSON shapes) ---

type wireGlobal struct {
	Cases       int `json:"cases"`
	Deaths      int `json:"deaths"`
	Recovered   int `json:"recovered"`
	Active      int `json:"active"`
	Critical    int `json:"critical"`
	TodayCases  int `json:"todayCases"`
	TodayDeaths int `json:"todayDeaths"`
}

type wireCountry struct {
	Country            string `json:"country"`
	Cases              int    `json:"cases"`
	Deaths             int    `json:"deaths"`
	Recovered          int    `json:"recovered"`
	Active             int    `json:"active"`
	TodayCases         int    `json:"todayCases"`
	Critical           int    `json:"critical"`
	CasesPerOneMillion int    `json:"casesPerOneMillion"`
	Continent          string `json:"continent"`
}

type wireState struct {
	State       string `json:"state"`
	Cases       int    `json:"cases"`
	Deaths      int    `json:"deaths"`
	Active      int    `json:"active"`
	TodayCases  int    `json:"todayCases"`
	TodayDeaths int    `json:"todayDeaths"`
}

type wireVaccine struct {
	Country  string         `json:"country"`
	Timeline map[string]int `json:"timeline"`
}

// --- Client methods ---

// GetGlobal fetches the global COVID-19 totals.
func (c *Client) GetGlobal(ctx context.Context) (*GlobalStats, error) {
	url := c.BaseURL + "/v3/covid-19/all"
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var w wireGlobal
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("parse global: %w", err)
	}
	return &GlobalStats{
		Cases:       w.Cases,
		Deaths:      w.Deaths,
		Recovered:   w.Recovered,
		Active:      w.Active,
		Critical:    w.Critical,
		TodayCases:  w.TodayCases,
		TodayDeaths: w.TodayDeaths,
	}, nil
}

// ListCountries fetches country stats sorted by the given field.
func (c *Client) ListCountries(ctx context.Context, sort string, limit int) ([]*CountryStats, error) {
	url := fmt.Sprintf("%s/v3/covid-19/countries?limit=%d&sort=%s", c.BaseURL, limit, sort)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var ws []wireCountry
	if err := json.Unmarshal(body, &ws); err != nil {
		return nil, fmt.Errorf("parse countries: %w", err)
	}
	out := make([]*CountryStats, 0, len(ws))
	for _, w := range ws {
		out = append(out, &CountryStats{
			Country:         w.Country,
			Cases:           w.Cases,
			Deaths:          w.Deaths,
			Recovered:       w.Recovered,
			Active:          w.Active,
			TodayCases:      w.TodayCases,
			Critical:        w.Critical,
			CasesPerMillion: w.CasesPerOneMillion,
			Continent:       w.Continent,
		})
	}
	return out, nil
}

// GetCountry fetches stats for a single country by name or code.
func (c *Client) GetCountry(ctx context.Context, country string) (*CountryStats, error) {
	url := fmt.Sprintf("%s/v3/covid-19/countries/%s", c.BaseURL, country)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var w wireCountry
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("parse country: %w", err)
	}
	return &CountryStats{
		Country:         w.Country,
		Cases:           w.Cases,
		Deaths:          w.Deaths,
		Recovered:       w.Recovered,
		Active:          w.Active,
		TodayCases:      w.TodayCases,
		Critical:        w.Critical,
		CasesPerMillion: w.CasesPerOneMillion,
		Continent:       w.Continent,
	}, nil
}

// ListStates fetches US state stats sorted by the given field.
func (c *Client) ListStates(ctx context.Context, sort string, limit int) ([]*StateStats, error) {
	url := fmt.Sprintf("%s/v3/covid-19/states?limit=%d&sort=%s", c.BaseURL, limit, sort)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var ws []wireState
	if err := json.Unmarshal(body, &ws); err != nil {
		return nil, fmt.Errorf("parse states: %w", err)
	}
	out := make([]*StateStats, 0, len(ws))
	for _, w := range ws {
		out = append(out, &StateStats{
			State:       w.State,
			Cases:       w.Cases,
			Deaths:      w.Deaths,
			Active:      w.Active,
			TodayCases:  w.TodayCases,
			TodayDeaths: w.TodayDeaths,
		})
	}
	return out, nil
}

// ListVaccines fetches vaccine coverage by country.
func (c *Client) ListVaccines(ctx context.Context, limit, lastdays int) ([]*VaccineCoverage, error) {
	url := fmt.Sprintf("%s/v3/covid-19/vaccine/coverage/countries?limit=%d&lastdays=%d", c.BaseURL, limit, lastdays)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var ws []wireVaccine
	if err := json.Unmarshal(body, &ws); err != nil {
		return nil, fmt.Errorf("parse vaccines: %w", err)
	}
	out := make([]*VaccineCoverage, 0, len(ws))
	for _, w := range ws {
		latestDate, latestCount := latestTimeline(w.Timeline)
		out = append(out, &VaccineCoverage{
			Country:     w.Country,
			LatestCount: latestCount,
			LatestDate:  latestDate,
		})
	}
	return out, nil
}

// latestTimeline finds the entry with the latest date in a timeline map.
// Timeline keys are in M/D/YY format (e.g. "3/4/23").
func latestTimeline(timeline map[string]int) (latestDate string, latestCount int) {
	var bestTime time.Time
	for dateStr, count := range timeline {
		t, err := time.Parse("1/2/06", dateStr)
		if err != nil {
			continue
		}
		if latestDate == "" || t.After(bestTime) {
			bestTime = t
			latestDate = dateStr
			latestCount = count
		}
	}
	return latestDate, latestCount
}
