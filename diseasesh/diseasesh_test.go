package diseasesh_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/diseasesh-cli/diseasesh"
)

func newTestClient(baseURL string) *diseasesh.Client {
	c := diseasesh.NewClient()
	c.BaseURL = baseURL
	c.Rate = 0
	return c
}

func TestGetGlobal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/all" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"cases":       704753890,
			"deaths":      7010681,
			"recovered":   675619811,
			"active":      22123398,
			"critical":    42195,
			"todayCases":  100,
			"todayDeaths": 10,
		})
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	g, err := c.GetGlobal(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if g.Cases != 704753890 {
		t.Errorf("Cases = %d, want 704753890", g.Cases)
	}
	if g.TodayCases != 100 {
		t.Errorf("TodayCases = %d, want 100", g.TodayCases)
	}
}

func TestListCountries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/countries" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"country": "USA", "cases": 111820082, "deaths": 1219487, "recovered": 105588540, "active": 5012055, "todayCases": 0, "critical": 1735, "casesPerOneMillion": 332413, "continent": "North America"},
			{"country": "India", "cases": 44690012, "deaths": 530779, "recovered": 44158086, "active": 1147, "todayCases": 0, "critical": 0, "casesPerOneMillion": 31820, "continent": "Asia"},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	countries, err := c.ListCountries(context.Background(), "cases", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(countries) != 2 {
		t.Fatalf("len = %d, want 2", len(countries))
	}
	if countries[0].Country != "USA" {
		t.Errorf("Country = %q, want USA", countries[0].Country)
	}
	if countries[0].CasesPerMillion != 332413 {
		t.Errorf("CasesPerMillion = %d, want 332413", countries[0].CasesPerMillion)
	}
}

func TestGetCountry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/countries/USA" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"country":            "USA",
			"cases":              111820082,
			"deaths":             1219487,
			"recovered":          105588540,
			"active":             5012055,
			"todayCases":         0,
			"critical":           1735,
			"casesPerOneMillion": 332413,
			"continent":          "North America",
		})
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	cs, err := c.GetCountry(context.Background(), "USA")
	if err != nil {
		t.Fatal(err)
	}
	if cs.Country != "USA" {
		t.Errorf("Country = %q, want USA", cs.Country)
	}
	if cs.Continent != "North America" {
		t.Errorf("Continent = %q, want North America", cs.Continent)
	}
}

func TestListVaccines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/covid-19/vaccine/coverage/countries" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"country": "Afghanistan", "timeline": map[string]any{
				"3/4/23": 22964700,
				"3/5/23": 22964750,
				"3/6/23": 22964800,
			}},
		})
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	vaccines, err := c.ListVaccines(context.Background(), 1, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(vaccines) != 1 {
		t.Fatalf("len = %d, want 1", len(vaccines))
	}
	if vaccines[0].Country != "Afghanistan" {
		t.Errorf("Country = %q, want Afghanistan", vaccines[0].Country)
	}
	if vaccines[0].LatestDate != "3/6/23" {
		t.Errorf("LatestDate = %q, want 3/6/23", vaccines[0].LatestDate)
	}
	if vaccines[0].LatestCount != 22964800 {
		t.Errorf("LatestCount = %d, want 22964800", vaccines[0].LatestCount)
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

	c := diseasesh.NewClient()
	c.Rate = 0
	c.Retries = 5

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
