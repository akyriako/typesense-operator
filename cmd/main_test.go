package main

import (
	"slices"
	"testing"
)

func TestParseWatchNamespaces(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		want    []string
		wantErr bool
	}{
		{name: "empty watches all namespaces", value: "", want: nil},
		{name: "single namespace", value: "search", want: []string{"search"}},
		{name: "trims spaces and removes duplicates", value: "team-b, team-a,team-b", want: []string{"team-a", "team-b"}},
		// These must fail: falling back to an empty list would widen the scope to every namespace.
		{name: "rejects only a separator", value: ",", wantErr: true},
		{name: "rejects only whitespace", value: " ", wantErr: true},
		{name: "rejects a trailing separator", value: "team-a,", wantErr: true},
		{name: "rejects a wildcard", value: "*", wantErr: true},
		{name: "rejects an invalid name", value: "Team_A", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseWatchNamespaces(tc.value)

			if (err != nil) != tc.wantErr {
				t.Fatalf("parseWatchNamespaces(%q) error = %v, want error: %t", tc.value, err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("parseWatchNamespaces(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}
