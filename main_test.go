package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ntsk/gh-issue-bulk-create/internal/github"
	"github.com/ntsk/gh-issue-bulk-create/pkg/models"
)

const testTemplate = `---
title: "{{title}}"
labels: "{{label}}"
---
{{body}}
`

type fakeClient struct {
	createErrors  map[string]error
	repoErr       error
	rateLimit     *models.RateLimitResponse
	rateLimitErr  error
	createdTitles []string
	createdRepos  []string
}

func (c *fakeClient) CreateIssue(issue *models.Issue, repo string) (*models.IssueResponse, error) {
	if err := c.createErrors[issue.Title]; err != nil {
		return nil, err
	}
	c.createdTitles = append(c.createdTitles, issue.Title)
	c.createdRepos = append(c.createdRepos, repo)
	number := len(c.createdTitles)
	return &models.IssueResponse{Number: number, URL: "https://github.com/mock/repo/issues/" + string(rune('0'+number))}, nil
}

func (c *fakeClient) GetCurrentRepository() (string, error) {
	if c.repoErr != nil {
		return "", c.repoErr
	}
	return "mock/repo", nil
}

func (c *fakeClient) GetRateLimit() (*models.RateLimitResponse, error) {
	if c.rateLimitErr != nil {
		return nil, c.rateLimitErr
	}
	if c.rateLimit != nil {
		return c.rateLimit, nil
	}
	return &models.RateLimitResponse{Rate: models.RateLimit{Limit: 5000, Remaining: 4999, Reset: 1234567890}}, nil
}

type runResult struct {
	code        int
	stdout      string
	stderr      string
	sleeps      []time.Duration
	clientCalls int
}

type runInput struct {
	template  string
	csv       string
	repo      string
	dryRun    bool
	stdin     string
	client    *fakeClient
	clientErr error
}

func runApp(t *testing.T, in runInput) runResult {
	t.Helper()

	dir := t.TempDir()
	opts := CommandLineOptions{repo: in.repo, dryRun: in.dryRun}
	if in.template != "" {
		opts.templateFile = filepath.Join(dir, "template.md")
		if err := os.WriteFile(opts.templateFile, []byte(in.template), 0o600); err != nil {
			t.Fatalf("Failed to write template: %v", err)
		}
	}
	if in.csv != "" {
		opts.csvFile = filepath.Join(dir, "data.csv")
		if err := os.WriteFile(opts.csvFile, []byte(in.csv), 0o600); err != nil {
			t.Fatalf("Failed to write CSV: %v", err)
		}
	}

	var stdout, stderr bytes.Buffer
	result := runResult{}
	a := &app{
		stdin:  strings.NewReader(in.stdin),
		stdout: &stdout,
		stderr: &stderr,
		newClient: func() (github.ClientInterface, error) {
			result.clientCalls++
			if in.clientErr != nil {
				return nil, in.clientErr
			}
			return in.client, nil
		},
		sleep: func(d time.Duration) {
			result.sleeps = append(result.sleeps, d)
		},
	}

	result.code = a.run(opts)
	result.stdout = stdout.String()
	result.stderr = stderr.String()
	return result
}

func assertContains(t *testing.T, name, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("Expected %s to contain %q, got:\n%s", name, want, got)
	}
}

func assertNotContains(t *testing.T, name, got, unwanted string) {
	t.Helper()
	if strings.Contains(got, unwanted) {
		t.Errorf("Expected %s not to contain %q, got:\n%s", name, unwanted, got)
	}
}

func assertTitles(t *testing.T, client *fakeClient, expected ...string) {
	t.Helper()
	if strings.Join(client.createdTitles, "|") != strings.Join(expected, "|") {
		t.Errorf("Expected created issues %q, got %q", expected, client.createdTitles)
	}
}

func TestRunDryRunWithRepoNeedsNoClient(t *testing.T) {
	result := runApp(t, runInput{
		template:  testTemplate,
		csv:       "title,label,body\nFirst,bug,Hello\nSecond,,World\n",
		repo:      "owner/repo",
		dryRun:    true,
		clientErr: errors.New("not authenticated"),
	})

	if result.code != 0 {
		t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
	}
	if result.clientCalls != 0 {
		t.Errorf("Expected no client to be created, got %d", result.clientCalls)
	}
	assertContains(t, "stdout", result.stdout, "Target repository: owner/repo")
	assertContains(t, "stdout", result.stdout, "Title: First")
	assertContains(t, "stdout", result.stdout, "Labels: [bug]")
	assertContains(t, "stdout", result.stdout, "Title: Second")
	assertContains(t, "stdout", result.stdout, "Body:\nWorld")
	if result.stderr != "" {
		t.Errorf("Expected empty stderr, got: %s", result.stderr)
	}
}

func TestRunDryRunResolvesRepository(t *testing.T) {
	client := &fakeClient{}
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\n",
		dryRun:   true,
		client:   client,
	})

	if result.code != 0 {
		t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
	}
	assertContains(t, "stdout", result.stdout, "Target repository: mock/repo")
	assertTitles(t, client)
}

func TestRunDryRunContinuesWithoutRepository(t *testing.T) {
	testCases := []struct {
		name      string
		client    *fakeClient
		clientErr error
	}{
		{name: "Client cannot be created", clientErr: errors.New("not authenticated")},
		{name: "Repository cannot be determined", client: &fakeClient{repoErr: errors.New("not a git repository")}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := runApp(t, runInput{
				template:  testTemplate,
				csv:       "title,label,body\nFirst,bug,Hello\n",
				dryRun:    true,
				client:    tc.client,
				clientErr: tc.clientErr,
			})

			if result.code != 0 {
				t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
			}
			assertContains(t, "stdout", result.stdout, "Title: First")
			assertNotContains(t, "stdout", result.stdout, "Target repository:")
			assertContains(t, "stderr", result.stderr, "Warning")
		})
	}
}

func TestRunCreatesIssues(t *testing.T) {
	client := &fakeClient{}
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\nSecond,,World\nThird,,!\n",
		repo:     "owner/repo",
		client:   client,
	})

	if result.code != 0 {
		t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
	}
	assertTitles(t, client, "First", "Second", "Third")
	for _, repo := range client.createdRepos {
		if repo != "owner/repo" {
			t.Errorf("Expected repo owner/repo, got %s", repo)
		}
	}
	assertContains(t, "stdout", result.stdout, "Issue #1 created: https://github.com/mock/repo/issues/1")
	assertContains(t, "stdout", result.stdout, "Issue #3 created")
	if len(result.sleeps) != 2 || result.sleeps[0] != time.Second || result.sleeps[1] != time.Second {
		t.Errorf("Expected a one second pause between requests, got %v", result.sleeps)
	}
	if result.stderr != "" {
		t.Errorf("Expected empty stderr, got: %s", result.stderr)
	}
}

func TestRunUsesCurrentRepository(t *testing.T) {
	client := &fakeClient{}
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\n",
		client:   client,
	})

	if result.code != 0 {
		t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
	}
	if len(client.createdRepos) != 1 || client.createdRepos[0] != "mock/repo" {
		t.Errorf("Expected issue in mock/repo, got %v", client.createdRepos)
	}
	if len(result.sleeps) != 0 {
		t.Errorf("Expected no pause for a single issue, got %v", result.sleeps)
	}
}

func TestRunReportsFailedIssues(t *testing.T) {
	client := &fakeClient{createErrors: map[string]error{"Second": errors.New("HTTP 422")}}
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\nSecond,,World\nThird,,!\n",
		repo:     "owner/repo",
		client:   client,
	})

	if result.code != 1 {
		t.Errorf("Expected exit code 1, got %d", result.code)
	}
	assertTitles(t, client, "First", "Third")
	assertContains(t, "stderr", result.stderr, "Failed to create issue for data row 2")
	assertContains(t, "stderr", result.stderr, "HTTP 422")
	assertContains(t, "stderr", result.stderr, "1 of 3 issues failed")
	assertNotContains(t, "stdout", result.stdout, "HTTP 422")
}

func TestRunFailsBeforeCreatingAnything(t *testing.T) {
	testCases := []struct {
		name           string
		input          runInput
		expectedStderr string
	}{
		{
			name:           "Missing arguments",
			input:          runInput{csv: "title\nFirst\n"},
			expectedStderr: "Both template file and CSV file must be specified",
		},
		{
			name:           "Invalid template",
			input:          runInput{template: "no front matter", csv: "title\nFirst\n"},
			expectedStderr: "Failed to parse issue template",
		},
		{
			name:           "Empty CSV",
			input:          runInput{template: testTemplate, csv: "\ufeff"},
			expectedStderr: "is empty",
		},
		{
			name:           "Empty header",
			input:          runInput{template: testTemplate, csv: "title,,body\nFirst,x,y\n"},
			expectedStderr: "All columns in the CSV file must have headers",
		},
		{
			name:           "Duplicate header",
			input:          runInput{template: testTemplate, csv: "title,label,body,title\nFirst,x,y,z\n"},
			expectedStderr: "unique header",
		},
		{
			name:           "No data rows",
			input:          runInput{template: testTemplate, csv: "title,label,body\n"},
			expectedStderr: "no data rows",
		},
		{
			name:           "Empty title",
			input:          runInput{template: testTemplate, csv: "title,label,body\nFirst,bug,Hello\n  ,bug,World\n"},
			expectedStderr: "data row 2: title is empty",
		},
		{
			name:           "Client cannot be created",
			input:          runInput{template: testTemplate, csv: "title,label,body\nFirst,bug,Hello\n", clientErr: errors.New("not authenticated")},
			expectedStderr: "not authenticated",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{}
			if tc.input.clientErr == nil {
				tc.input.client = client
			}
			tc.input.repo = "owner/repo"
			result := runApp(t, tc.input)

			if result.code != 1 {
				t.Errorf("Expected exit code 1, got %d", result.code)
			}
			assertContains(t, "stderr", result.stderr, tc.expectedStderr)
			assertTitles(t, client)
		})
	}
}

func TestRunFailsWhenRepositoryIsUnknown(t *testing.T) {
	client := &fakeClient{repoErr: errors.New("not a git repository")}
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\n",
		client:   client,
	})

	if result.code != 1 {
		t.Errorf("Expected exit code 1, got %d", result.code)
	}
	assertContains(t, "stderr", result.stderr, "Failed to determine repository")
	assertTitles(t, client)
}

func TestRunDryRunReportsEmptyTitle(t *testing.T) {
	result := runApp(t, runInput{
		template: testTemplate,
		csv:      "title,label,body\nFirst,bug,Hello\n,bug,World\n",
		repo:     "owner/repo",
		dryRun:   true,
	})

	if result.code != 1 {
		t.Errorf("Expected exit code 1, got %d", result.code)
	}
	assertContains(t, "stdout", result.stdout, "Title: First")
	assertContains(t, "stdout", result.stdout, "Body:\nWorld")
	assertContains(t, "stderr", result.stderr, "data row 2: title is empty")
}

func TestRunMissingVariablePrompt(t *testing.T) {
	testCases := []struct {
		name            string
		csv             string
		stdin           string
		expectedCode    int
		expectedCreated []string
		expectPrompt    bool
	}{
		{
			name:            "Missing variable is declined",
			csv:             "title,label\nFirst,bug\n",
			stdin:           "n\n",
			expectedCode:    0,
			expectedCreated: nil,
			expectPrompt:    true,
		},
		{
			name:            "Missing variable is accepted",
			csv:             "title,label\nFirst,bug\n",
			stdin:           "y\n",
			expectedCode:    0,
			expectedCreated: []string{"First"},
			expectPrompt:    true,
		},
		{
			name:            "Missing variable with unused header is declined",
			csv:             "extra,title,label\nx,First,bug\n",
			stdin:           "n\n",
			expectedCode:    0,
			expectedCreated: nil,
			expectPrompt:    true,
		},
		{
			name:            "Missing variable with unused header and no answer",
			csv:             "extra,title,label\nx,First,bug\n",
			stdin:           "",
			expectedCode:    0,
			expectedCreated: nil,
			expectPrompt:    true,
		},
		{
			name:            "Missing variable with unused header is accepted",
			csv:             "extra,title,label\nx,First,bug\n",
			stdin:           "YES\n",
			expectedCode:    0,
			expectedCreated: []string{"First"},
			expectPrompt:    true,
		},
		{
			name:            "Unused header only does not prompt",
			csv:             "extra,title,label,body\nx,First,bug,Hello\n",
			stdin:           "",
			expectedCode:    0,
			expectedCreated: []string{"First"},
			expectPrompt:    false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{}
			result := runApp(t, runInput{
				template: testTemplate,
				csv:      tc.csv,
				repo:     "owner/repo",
				stdin:    tc.stdin,
				client:   client,
			})

			if result.code != tc.expectedCode {
				t.Errorf("Expected exit code %d, got %d (stderr: %s)", tc.expectedCode, result.code, result.stderr)
			}
			assertTitles(t, client, tc.expectedCreated...)
			if tc.expectPrompt {
				assertContains(t, "stdout", result.stdout, "Do you want to continue? (y/N)")
			} else {
				assertNotContains(t, "stdout", result.stdout, "Do you want to continue?")
			}
			if tc.expectPrompt && len(tc.expectedCreated) == 0 {
				assertContains(t, "stdout", result.stdout, "Aborted.")
			}
		})
	}
}

func TestRunRateLimit(t *testing.T) {
	lowRateLimit := &models.RateLimitResponse{Rate: models.RateLimit{Limit: 5000, Remaining: 1, Reset: 1234567890}}

	testCases := []struct {
		name            string
		client          *fakeClient
		stdin           string
		expectedCreated []string
		expectedStdout  string
		expectedStderr  string
	}{
		{
			name:            "Sufficient rate limit",
			client:          &fakeClient{},
			expectedCreated: []string{"First", "Second"},
			expectedStdout:  "Rate limit looks sufficient for 2 issues",
		},
		{
			name:            "Insufficient rate limit is declined",
			client:          &fakeClient{rateLimit: lowRateLimit},
			stdin:           "n\n",
			expectedCreated: nil,
			expectedStdout:  "Aborted.",
		},
		{
			name:            "Insufficient rate limit is accepted",
			client:          &fakeClient{rateLimit: lowRateLimit},
			stdin:           "y\n",
			expectedCreated: []string{"First", "Second"},
			expectedStdout:  "Not enough rate limit remaining (1) for 2 issues",
		},
		{
			name:            "Rate limit check fails",
			client:          &fakeClient{rateLimitErr: errors.New("HTTP 500")},
			expectedCreated: []string{"First", "Second"},
			expectedStderr:  "Warning: Failed to check rate limit",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := runApp(t, runInput{
				template: testTemplate,
				csv:      "title,label,body\nFirst,bug,Hello\nSecond,,World\n",
				repo:     "owner/repo",
				stdin:    tc.stdin,
				client:   tc.client,
			})

			if result.code != 0 {
				t.Errorf("Expected exit code 0, got %d (stderr: %s)", result.code, result.stderr)
			}
			assertTitles(t, tc.client, tc.expectedCreated...)
			assertContains(t, "stdout", result.stdout, tc.expectedStdout)
			assertContains(t, "stderr", result.stderr, tc.expectedStderr)
		})
	}
}
