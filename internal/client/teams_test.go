// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListTeams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/teams" && r.URL.Path != "/teams/" {
			t.Errorf("expected teams path, got %s", r.URL.Path)
		}
		if r.URL.Query().Get("search_query") != "engineers" {
			t.Errorf("expected search_query, got %q", r.URL.Query().Get("search_query"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(teamListResponse{
			Teams: []Team{{ID: "team-1", Name: "Platform Engineers", Slug: "platform-engineers"}},
			Total: 1,
		})
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	teams, total, err := c.ListTeams(context.Background(), "engineers", 0, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(teams) != 1 || teams[0].ID != "team-1" {
		t.Fatalf("unexpected teams: %+v total=%d", teams, total)
	}
}

func TestFindTeam(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(teamListResponse{
			Teams: []Team{
				{ID: "team-1", Name: "platform-engineers", Slug: "platform-engineers"},
				{ID: "team-2", Name: "other", Slug: "other"},
			},
			Total: 2,
		})
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	team, err := c.FindTeam(context.Background(), "Platform-Engineers")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if team == nil || team.ID != "team-1" {
		t.Fatalf("unexpected team: %+v", team)
	}
}

func TestFindTeamAmbiguous(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(teamListResponse{
			Teams: []Team{
				{ID: "team-1", Name: "engineers", Slug: "engineers-1"},
				{ID: "team-2", Name: "engineers", Slug: "engineers-2"},
			},
			Total: 2,
		})
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	if _, err := c.FindTeam(context.Background(), "engineers"); err == nil {
		t.Fatal("expected ambiguity error, got nil")
	}
}

func TestGetTeamFallbackToList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/teams/team-1", "/teams/team-1/":
			w.WriteHeader(http.StatusUnauthorized)
		case "/teams", "/teams/":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(teamListResponse{
				Teams: []Team{{ID: "team-1", Name: "team one", Slug: "team-one"}},
				Total: 1,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	team, err := c.GetTeam(context.Background(), "team-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if team == nil || team.ID != "team-1" {
		t.Fatalf("unexpected team: %+v", team)
	}
}
