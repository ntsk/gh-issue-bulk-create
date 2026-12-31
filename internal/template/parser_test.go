package template

import (
	"reflect"
	"testing"

	"github.com/ntsk/gh-issue-bulk-create/pkg/models"
)

func parseAndRender(content string, data map[string]string) (*models.Issue, error) {
	tmpl, err := NewParser().ParseTemplate(content)
	if err != nil {
		return nil, err
	}
	return NewRenderer().RenderIssue(tmpl, data), nil
}

func TestParseTemplate(t *testing.T) {
	// Test cases
	testCases := []struct {
		name           string
		content        string
		expectedTitle  string
		expectedBody   string
		expectedLabels []string
		expectedError  bool
	}{
		{
			name: "Valid issue template",
			content: `---
title: "Test Issue"
labels: bug, enhancement
assignees: user1, user2
---
This is the body of the issue.
With multiple lines.`,
			expectedTitle:  "Test Issue",
			expectedBody:   "This is the body of the issue.\nWith multiple lines.",
			expectedLabels: []string{"bug", "enhancement"},
			expectedError:  false,
		},
		{
			name:          "No front matter",
			content:       "This is just content without front matter.",
			expectedError: true,
		},
		{
			name: "Invalid front matter format",
			content: `---
This is not valid YAML
---
Content`,
			expectedError: true,
		},
		{
			name: "Missing closing delimiter",
			content: `---
title: "Test"
Content without closing front matter delimiter`,
			expectedError: true,
		},
		{
			name: "Array labels",
			content: `---
title: "Test Issue"
labels:
  - bug
  - enhancement
---
Body content`,
			expectedTitle:  "Test Issue",
			expectedBody:   "Body content",
			expectedLabels: []string{"bug", "enhancement"},
			expectedError:  false,
		},
	}

	// Run test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			issue, err := parseAndRender(tc.content, nil)

			// Check error expectation
			if tc.expectedError && err == nil {
				t.Error("Expected error, got nil")
				return
			}

			if !tc.expectedError && err != nil {
				t.Errorf("Expected no error, got: %v", err)
				return
			}

			// Skip further checks if we expected an error
			if tc.expectedError {
				return
			}

			// Check issue properties
			if issue.Title != tc.expectedTitle {
				t.Errorf("Expected title '%s', got '%s'", tc.expectedTitle, issue.Title)
			}

			if issue.Body != tc.expectedBody {
				t.Errorf("Expected body '%s', got '%s'", tc.expectedBody, issue.Body)
			}

			if !reflect.DeepEqual(issue.Labels, tc.expectedLabels) {
				t.Errorf("Expected labels %v, got %v", tc.expectedLabels, issue.Labels)
			}
		})
	}
}

func TestParseTemplateListFields(t *testing.T) {
	// Test cases
	testCases := []struct {
		name              string
		content           string
		expectedLabels    []string
		expectedAssignees []string
	}{
		{
			name: "Empty value",
			content: `---
title: "Test Issue"
labels: ""
assignees: ""
---
Body content`,
			expectedLabels:    []string{},
			expectedAssignees: []string{},
		},
		{
			name: "Trailing empty value",
			content: `---
title: "Test Issue"
labels: "bug, "
assignees: "user1, "
---
Body content`,
			expectedLabels:    []string{"bug"},
			expectedAssignees: []string{"user1"},
		},
		{
			name: "Array with empty value",
			content: `---
title: "Test Issue"
labels:
  - "bug"
  - ""
assignees:
  - "user1"
  - ""
---
Body content`,
			expectedLabels:    []string{"bug"},
			expectedAssignees: []string{"user1"},
		},
		{
			name: "Whitespace-only value",
			content: `---
title: "Test Issue"
labels: "   "
assignees: "   "
---
Body content`,
			expectedLabels:    []string{},
			expectedAssignees: []string{},
		},
		{
			name: "Array with whitespace-only value",
			content: `---
title: "Test Issue"
labels:
  - "bug"
  - "   "
assignees:
  - "user1"
  - "   "
---
Body content`,
			expectedLabels:    []string{"bug"},
			expectedAssignees: []string{"user1"},
		},
		{
			name: "Array with padded value",
			content: `---
title: "Test Issue"
labels:
  - " bug "
assignees:
  - " user1 "
---
Body content`,
			expectedLabels:    []string{"bug"},
			expectedAssignees: []string{"user1"},
		},
		{
			name: "Empty array",
			content: `---
title: "Test Issue"
labels: []
assignees: []
---
Body content`,
			expectedLabels:    []string{},
			expectedAssignees: []string{},
		},
		{
			name: "Missing keys",
			content: `---
title: "Test Issue"
---
Body content`,
			expectedLabels:    []string{},
			expectedAssignees: []string{},
		},
	}

	// Run test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			issue, err := parseAndRender(tc.content, nil)
			if err != nil {
				t.Fatalf("Expected no error, got: %v", err)
			}

			if !reflect.DeepEqual(issue.Labels, tc.expectedLabels) {
				t.Errorf("Expected labels %v, got %v", tc.expectedLabels, issue.Labels)
			}

			if !reflect.DeepEqual(issue.Assignees, tc.expectedAssignees) {
				t.Errorf("Expected assignees %v, got %v", tc.expectedAssignees, issue.Assignees)
			}
		})
	}
}

func TestParseTemplateAndRenderIssue(t *testing.T) {
	testCases := []struct {
		name     string
		content  string
		data     map[string]string
		expected models.Issue
	}{
		{
			name: "Unquoted numeric milestone variable",
			content: `---
title: "{{title}}"
milestone: {{ms}}
---
Body`,
			data: map[string]string{"title": "Hello", "ms": "3"},
			expected: models.Issue{
				Title: "Hello", Body: "Body", Milestone: "3",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Quoted numeric milestone variable",
			content: `---
title: "{{title}}"
milestone: "{{ms}}"
---
Body`,
			data: map[string]string{"title": "Hello", "ms": "3"},
			expected: models.Issue{
				Title: "Hello", Body: "Body", Milestone: "3",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Literal numeric milestone and title",
			content: `---
title: 123
milestone: 3
---
Body`,
			expected: models.Issue{
				Title: "123", Body: "Body", Milestone: "3",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Empty milestone value",
			content: `---
title: "{{title}}"
milestone: {{ms}}
---
Body`,
			data: map[string]string{"title": "Hello", "ms": ""},
			expected: models.Issue{
				Title: "Hello", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Unquoted title with numeric value",
			content: `---
title: {{title}}
---
Body`,
			data: map[string]string{"title": "123"},
			expected: models.Issue{
				Title: "123", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Unquoted title with colon in value",
			content: `---
title: {{title}}
---
Body`,
			data: map[string]string{"title": "foo: bar # baz"},
			expected: models.Issue{
				Title: "foo: bar # baz", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Title value with double quotes",
			content: `---
title: "{{title}}"
---
Body`,
			data: map[string]string{"title": `Say "hi" now`},
			expected: models.Issue{
				Title: `Say "hi" now`, Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Title value with backslash and single quote",
			content: `---
title: '{{title}}'
---
Body`,
			data: map[string]string{"title": `it's C:\new`},
			expected: models.Issue{
				Title: `it's C:\new`, Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Title value with front matter delimiter",
			content: `---
title: "{{title}}"
---
Body`,
			data: map[string]string{"title": "foo --- bar"},
			expected: models.Issue{
				Title: "foo --- bar", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Title mixing text and variables",
			content: `---
title: "[{{kind}}] {{ title }}"
---
Body`,
			data: map[string]string{"kind": "bug", "title": "Hello"},
			expected: models.Issue{
				Title: "[bug] Hello", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Body with horizontal rule and delimiter in value",
			content: `---
title: "T"
---
Above

---

{{text}}`,
			data: map[string]string{"text": "a\n---\nb"},
			expected: models.Issue{
				Title: "T", Body: "Above\n\n---\n\na\n---\nb",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Body is trimmed after rendering",
			content: `---
title: "T"
---

Version: {{version}}
`,
			data: map[string]string{"version": "16.0 "},
			expected: models.Issue{
				Title: "T", Body: "Version: 16.0",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Comma separated labels with empty variable",
			content: `---
title: "T"
labels: "{{label1}}, {{label2}}"
assignees: "{{assignee}}"
---
Body`,
			data: map[string]string{"label1": "bug", "label2": "", "assignee": "alice"},
			expected: models.Issue{
				Title: "T", Body: "Body",
				Labels: []string{"bug"}, Assignees: []string{"alice"},
			},
		},
		{
			name: "Unquoted comma separated labels",
			content: `---
title: "T"
labels: {{label1}}, {{label2}}
---
Body`,
			data: map[string]string{"label1": "bug", "label2": "good first issue"},
			expected: models.Issue{
				Title: "T", Body: "Body",
				Labels: []string{"bug", "good first issue"}, Assignees: []string{},
			},
		},
		{
			name: "Comma separated value in a single variable",
			content: `---
title: "T"
labels: "{{labels}}"
---
Body`,
			data: map[string]string{"labels": "bug, frontend"},
			expected: models.Issue{
				Title: "T", Body: "Body",
				Labels: []string{"bug", "frontend"}, Assignees: []string{},
			},
		},
		{
			name: "List labels with variables and numeric entry",
			content: `---
title: "T"
labels:
  - "{{label1}}"
  - {{label2}}
  - 123
assignees: [{{a1}}, "{{a2}}"]
---
Body`,
			data: map[string]string{"label1": "bug", "label2": "", "a1": "alice", "a2": "bob"},
			expected: models.Issue{
				Title: "T", Body: "Body",
				Labels: []string{"bug", "123"}, Assignees: []string{"alice", "bob"},
			},
		},
		{
			name: "Variable missing from data",
			content: `---
title: "{{title}}{{missing}}"
---
Body {{missing}}end`,
			data: map[string]string{"title": "Hello"},
			expected: models.Issue{
				Title: "Hello", Body: "Body end",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Value containing variable syntax is not expanded again",
			content: `---
title: "{{title}}"
---
{{body}}`,
			data: map[string]string{"title": "{{body}}", "body": "{{title}}"},
			expected: models.Issue{
				Title: "{{body}}", Body: "{{title}}",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name:    "CRLF line endings",
			content: "---\r\ntitle: \"{{title}}\"\r\nlabels: bug\r\n---\r\nBody\r\n",
			data:    map[string]string{"title": "Hello"},
			expected: models.Issue{
				Title: "Hello", Body: "Body",
				Labels: []string{"bug"}, Assignees: []string{},
			},
		},
		{
			name: "Title is trimmed after rendering",
			content: `---
title: {{a}} {{b}}
---
Body`,
			data: map[string]string{"a": " A", "b": ""},
			expected: models.Issue{
				Title: "A", Body: "Body",
				Labels: []string{}, Assignees: []string{},
			},
		},
		{
			name: "Unquoted flow sequence entries are split on commas",
			content: `---
title: "T"
labels: [{{l}}, "{{q}}"]
assignees:
  - {{l}}
---
Body`,
			data: map[string]string{"l": "a,b", "q": "c,d"},
			expected: models.Issue{
				Title: "T", Body: "Body",
				Labels: []string{"a", "b", "c,d"}, Assignees: []string{"a,b"},
			},
		},
		{
			name: "Aliases",
			content: `---
x: &x foo
shared: &shared "{{a}}, bar"
list: &list
  - one
  - "{{a}}"
title: *shared
labels: [*x, "{{a}}"]
assignees: *list
milestone: *x
---
Body`,
			data: map[string]string{"a": "A"},
			expected: models.Issue{
				Title: "A, bar", Body: "Body", Milestone: "foo",
				Labels: []string{"foo", "A"}, Assignees: []string{"one", "A"},
			},
		},
		{
			name: "Merge keys",
			content: `---
defaults: &d
  title: "D {{t}}"
  labels: bug
  milestone: 1
other: &o
  assignees: alice
<<: [*d, *o]
milestone: 2
---
Body`,
			data: map[string]string{"t": "Foo"},
			expected: models.Issue{
				Title: "D Foo", Body: "Body", Milestone: "2",
				Labels: []string{"bug"}, Assignees: []string{"alice"},
			},
		},
		{
			name: "Variable names with hyphen, space and non-ASCII",
			content: `---
title: "{{my-title}}"
---
{{os version}} {{説明}}`,
			data: map[string]string{"my-title": "Hello", "os version": "14", "説明": "テスト"},
			expected: models.Issue{
				Title: "Hello", Body: "14 テスト",
				Labels: []string{}, Assignees: []string{},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			issue, err := parseAndRender(tc.content, tc.data)
			if err != nil {
				t.Fatalf("Expected no error, got: %v", err)
			}

			if !reflect.DeepEqual(*issue, tc.expected) {
				t.Errorf("Expected issue %#v, got %#v", tc.expected, *issue)
			}
		})
	}
}

func TestParseTemplateErrors(t *testing.T) {
	testCases := []struct {
		name    string
		content string
	}{
		{
			name:    "Delimiter not on its own line",
			content: "---title: x---\nBody",
		},
		{
			name:    "Front matter is a list",
			content: "---\n- a\n- b\n---\nBody",
		},
		{
			name:    "Empty content",
			content: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewParser().ParseTemplate(tc.content); err == nil {
				t.Error("Expected error, got nil")
			}
		})
	}
}
