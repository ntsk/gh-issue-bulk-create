// Package models provides data structures used throughout the application.
// It includes models for GitHub issues and related entities.
package models

// Issue represents a GitHub issue with its metadata
type Issue struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Labels    []string `json:"labels,omitempty"`
	Assignees []string `json:"assignees,omitempty"`
	Milestone string   `json:"milestone,omitempty"`
}

// IssueResponse represents a GitHub API response when creating an issue
type IssueResponse struct {
	Number int    `json:"number"`
	URL    string `json:"html_url"`
}

// RateLimit represents GitHub API rate limit information
type RateLimit struct {
	Limit     int `json:"limit"`
	Remaining int `json:"remaining"`
	Reset     int `json:"reset"`
}

// RateLimitResponse represents GitHub API rate limit response
type RateLimitResponse struct {
	Rate RateLimit `json:"rate"`
}
