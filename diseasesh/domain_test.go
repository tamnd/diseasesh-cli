package diseasesh

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions.
// The client's HTTP behaviour is covered in diseasesh_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "diseasesh" {
		t.Errorf("Scheme = %q, want diseasesh", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "diseasesh" {
		t.Errorf("Identity.Binary = %q, want diseasesh", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"US", "country_code", "US"},
		{"USA", "country", "USA"},
		{"United States", "country", "United States"},
		{"india", "country", "india"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType, id, want string
	}{
		{"country", "USA", "https://disease.sh/v3/covid-19/countries/USA"},
		{"country_code", "US", "https://disease.sh/v3/covid-19/countries/US"},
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
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("expected error for unknown uriType, got nil")
	}
}

func TestLatestTimeline(t *testing.T) {
	timeline := map[string]int{
		"3/4/23": 100,
		"3/5/23": 200,
		"3/6/23": 300,
	}
	date, count := latestTimeline(timeline)
	if date != "3/6/23" {
		t.Errorf("date = %q, want 3/6/23", date)
	}
	if count != 300 {
		t.Errorf("count = %d, want 300", count)
	}
}
