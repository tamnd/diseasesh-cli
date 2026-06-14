package diseasesh

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// Offline tests: URI driver string functions and host wiring. No network needed.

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
		{"US", "stats", "US"},
		{"Germany", "stats", "Germany"},
		{"global", "stats", "global"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return an error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("stats", "US")
	want := BaseURL + "/v3/covid-19/countries/US"
	if err != nil || got != want {
		t.Errorf("Locate(stats, US) = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateGlobal(t *testing.T) {
	got, err := Domain{}.Locate("stats", "global")
	want := BaseURL + "/v3/covid-19/all"
	if err != nil || got != want {
		t.Errorf("Locate(stats, global) = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("Locate with unknown type should return error")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	s := &Stats{Name: "Global", Cases: 700000000, Deaths: 7000000}
	u, err := h.Mint(s)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "diseasesh://stats/Global"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("diseasesh", "US")
	if err != nil || got.String() != "diseasesh://stats/US" {
		t.Errorf("ResolveOn = (%q, %v), want diseasesh://stats/US", got.String(), err)
	}
}
