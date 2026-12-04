// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Team is a ContextForge team.
type Team struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	CreatedBy   string  `json:"created_by"`
	IsPersonal  bool    `json:"is_personal"`
	Visibility  *string `json:"visibility"`
	MaxMembers  *int    `json:"max_members"`
	MemberCount int     `json:"member_count"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	IsActive    bool    `json:"is_active"`
}

type teamListResponse struct {
	Teams []Team `json:"teams"`
	Total int    `json:"total"`
}

// ListTeams returns one page of visible teams matching search (if non-empty).
func (c *Client) ListTeams(ctx context.Context, search string, skip, limit int) ([]Team, int, error) {
	if limit <= 0 {
		limit = 50
	}
	query := map[string]string{
		"skip":  fmt.Sprintf("%d", skip),
		"limit": fmt.Sprintf("%d", limit),
	}
	if search != "" {
		query["search_query"] = search
	}

	body, statusCode, err := c.doRequestWithQuery(ctx, http.MethodGet, "teams", query, nil)
	if err != nil {
		return nil, 0, err
	}
	if statusCode != http.StatusOK {
		return nil, 0, newAPIError(statusCode, body)
	}

	var result teamListResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, 0, fmt.Errorf("decoding teams response: %w", err)
	}
	return result.Teams, result.Total, nil
}

// GetTeam returns a team by ID. Some ContextForge versions reject bearer tokens
// on the detail endpoint, so this falls back to the list endpoint when needed.
func (c *Client) GetTeam(ctx context.Context, teamID string) (*Team, error) {
	path := fmt.Sprintf("teams/%s", url.PathEscape(teamID))
	body, statusCode, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
			return c.findTeamByIDViaList(ctx, teamID)
		}
		return nil, err
	}
	if statusCode == http.StatusNotFound {
		return nil, nil
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return c.findTeamByIDViaList(ctx, teamID)
	}
	if statusCode != http.StatusOK {
		return nil, newAPIError(statusCode, body)
	}

	var team Team
	if err := json.Unmarshal(body, &team); err != nil {
		return nil, fmt.Errorf("decoding team response: %w", err)
	}
	return &team, nil
}

// FindTeam finds exactly one team by case-insensitive name or exact slug.
func (c *Client) FindTeam(ctx context.Context, nameOrSlug string) (*Team, error) {
	const pageSize = 100
	skip := 0
	var matches []Team

	for {
		teams, total, err := c.ListTeams(ctx, nameOrSlug, skip, pageSize)
		if err != nil {
			return nil, err
		}
		for _, team := range teams {
			if strings.EqualFold(team.Name, nameOrSlug) || team.Slug == nameOrSlug {
				matches = append(matches, team)
			}
		}
		if len(teams) == 0 || skip+len(teams) >= total {
			break
		}
		skip += len(teams)
	}

	switch len(matches) {
	case 0:
		return nil, nil
	case 1:
		return &matches[0], nil
	default:
		return nil, fmt.Errorf("multiple teams match %q; use the team id instead", nameOrSlug)
	}
}

func (c *Client) findTeamByIDViaList(ctx context.Context, teamID string) (*Team, error) {
	const pageSize = 100
	skip := 0
	for {
		teams, total, err := c.ListTeams(ctx, "", skip, pageSize)
		if err != nil {
			return nil, err
		}
		for _, team := range teams {
			if team.ID == teamID {
				return &team, nil
			}
		}
		if len(teams) == 0 || skip+len(teams) >= total {
			return nil, nil
		}
		skip += len(teams)
	}
}
