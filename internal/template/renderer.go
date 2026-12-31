// Package template provides functionality for parsing and rendering markdown templates.
// It includes both parsing of front matter in markdown files and rendering templates with data.
package template

import (
	"regexp"
	"strings"

	"github.com/ntsk/gh-issue-bulk-create/pkg/models"
)

var variablePattern = regexp.MustCompile(`{{([^}]+)}}`)

// Renderer provides template rendering functionality
type Renderer struct{}

// NewRenderer creates a new template renderer
func NewRenderer() *Renderer {
	return &Renderer{}
}

// ExtractVariables extracts all Mustache variable names from a template string
func (r *Renderer) ExtractVariables(tmplContent string) []string {
	matches := variablePattern.FindAllStringSubmatch(tmplContent, -1)

	variableSet := make(map[string]struct{})
	for _, match := range matches {
		if len(match) > 1 {
			varName := strings.TrimSpace(match[1])
			variableSet[varName] = struct{}{}
		}
	}

	variables := make([]string, 0, len(variableSet))
	for varName := range variableSet {
		variables = append(variables, varName)
	}

	return variables
}

// Render processes a template with the provided data
func (r *Renderer) Render(tmplContent string, data map[string]string) string {
	return variablePattern.ReplaceAllStringFunc(tmplContent, func(match string) string {
		return data[strings.TrimSpace(match[2:len(match)-2])]
	})
}

func (r *Renderer) RenderIssue(tmpl *IssueTemplate, data map[string]string) *models.Issue {
	return &models.Issue{
		Title:     strings.TrimSpace(r.Render(tmpl.title, data)),
		Body:      strings.TrimSpace(r.Render(tmpl.body, data)),
		Labels:    r.renderListField(tmpl.labels, data),
		Assignees: r.renderListField(tmpl.assignees, data),
		Milestone: strings.TrimSpace(r.Render(tmpl.milestone, data)),
	}
}

func (r *Renderer) renderListField(items []listItem, data map[string]string) []string {
	result := []string{}

	for _, item := range items {
		entries := []string{r.Render(item.text, data)}
		if item.splitOnComma {
			entries = strings.Split(entries[0], ",")
		}
		for _, entry := range entries {
			if entry = strings.TrimSpace(entry); entry != "" {
				result = append(result, entry)
			}
		}
	}

	return result
}
