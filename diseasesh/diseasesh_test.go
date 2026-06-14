package diseasesh

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(srv *httptest.Server) *Client {
	c := NewClient()
	c.Rate = 0
	c.Retries = 0
	c.HTTP = &http.Client{Timeout: 5 * time.Second}
	c.BaseURL = srv.URL
	return c
}

func TestGet_UserAgent(t *testing.T) {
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
		t.Errorf("body = %q, want ok", body)
	}
}

func TestGet_RetriesOn503(t *testing.T) {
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
}

func TestGlobal(t *testing.T) {
	const resp = `{"updated":1749000000000,"cases":704753890,"todayCases":0,"deaths":7010681,"todayDeaths":0,"recovered":704751890,"todayRecovered":0,"active":1913,"critical":0,"population":7944935131}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/all" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	s, err := c.Global(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Global" {
		t.Errorf("Name = %q, want Global", s.Name)
	}
	if s.Cases != 704753890 {
		t.Errorf("Cases = %d, want 704753890", s.Cases)
	}
	if s.Deaths != 7010681 {
		t.Errorf("Deaths = %d, want 7010681", s.Deaths)
	}
	if s.Active != 1913 {
		t.Errorf("Active = %d, want 1913", s.Active)
	}
	if s.Population != 7944935131 {
		t.Errorf("Population = %d, want 7944935131", s.Population)
	}
}

func TestCountry(t *testing.T) {
	const resp = `{"updated":1749000000000,"country":"USA","cases":111820082,"todayCases":0,"deaths":1219487,"todayDeaths":0,"recovered":111820082,"todayRecovered":0,"active":10000,"population":331449281}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/countries/US" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("strict") != "true" {
			t.Error("missing strict=true query param")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	s, err := c.Country(context.Background(), "US")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "USA" {
		t.Errorf("Name = %q, want USA", s.Name)
	}
	if s.Cases != 111820082 {
		t.Errorf("Cases = %d, want 111820082", s.Cases)
	}
}

func TestCountries(t *testing.T) {
	const resp = `[{"updated":1749000000000,"country":"USA","cases":111820082,"todayCases":0,"deaths":1219487,"todayDeaths":0,"recovered":111820082,"todayRecovered":0,"active":10000,"population":331449281},{"updated":1749000000000,"country":"India","cases":45000000,"todayCases":0,"deaths":530779,"todayDeaths":0,"recovered":45000000,"todayRecovered":0,"active":5000,"population":1393409038}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/countries" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("sort"); got != "cases" {
			t.Errorf("sort = %q, want cases", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.Countries(context.Background(), "cases", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].Name != "USA" {
		t.Errorf("items[0].Name = %q, want USA", items[0].Name)
	}
	if items[1].Name != "India" {
		t.Errorf("items[1].Name = %q, want India", items[1].Name)
	}
}

func TestCountries_Limit(t *testing.T) {
	const resp = `[{"country":"USA","cases":1},{"country":"India","cases":2},{"country":"France","cases":3}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.Countries(context.Background(), "cases", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Errorf("len(items) = %d, want 2 (limit applied)", len(items))
	}
}

func TestContinents(t *testing.T) {
	const resp = `[{"updated":1749000000000,"continent":"Europe","cases":253406198,"todayCases":0,"deaths":2000000,"todayDeaths":0,"recovered":253000000,"todayRecovered":0,"active":400000,"population":742648010},{"updated":1749000000000,"continent":"Asia","cases":200000000,"todayCases":0,"deaths":1500000,"todayDeaths":0,"recovered":200000000,"todayRecovered":0,"active":300000,"population":4641054775}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/continents" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.Continents(context.Background(), "cases")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].Name != "Europe" {
		t.Errorf("items[0].Name = %q, want Europe", items[0].Name)
	}
	if items[1].Name != "Asia" {
		t.Errorf("items[1].Name = %q, want Asia", items[1].Name)
	}
}
