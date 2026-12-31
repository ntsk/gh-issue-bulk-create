// Package template provides functionality for parsing and rendering markdown templates.
// It includes both parsing of front matter in markdown files and rendering templates with data.
package template

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const frontMatterDelimiter = "---"

const (
	placeholderStart = "\uE000"
	placeholderEnd   = "\uE001"
)

var placeholderPattern = regexp.MustCompile(placeholderStart + `(\d+)` + placeholderEnd)

type listField struct {
	items        []string
	splitOnComma bool
}

type IssueTemplate struct {
	title     string
	labels    listField
	assignees listField
	milestone string
	body      string
}

// Parser provides markdown parsing functionality
type Parser struct{}

// NewParser creates a new markdown parser
func NewParser() *Parser {
	return &Parser{}
}

func (p *Parser) ParseTemplate(content string) (*IssueTemplate, error) {
	frontMatter, body, err := splitFrontMatter(content)
	if err != nil {
		return nil, err
	}

	var variables []string
	protected := variablePattern.ReplaceAllStringFunc(frontMatter, func(match string) string {
		variables = append(variables, match)
		return placeholderStart + strconv.Itoa(len(variables)-1) + placeholderEnd
	})
	restore := func(value string) string {
		return placeholderPattern.ReplaceAllStringFunc(value, func(match string) string {
			index, err := strconv.Atoi(placeholderPattern.FindStringSubmatch(match)[1])
			if err != nil || index >= len(variables) {
				return match
			}
			return variables[index]
		})
	}

	var document yaml.Node
	if err := yaml.Unmarshal([]byte(protected), &document); err != nil {
		return nil, fmt.Errorf("failed to parse front matter: %v", err)
	}

	tmpl := &IssueTemplate{body: body}
	if len(document.Content) == 0 {
		return tmpl, nil
	}

	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("failed to parse front matter: expected key-value pairs")
	}

	for i := 0; i+1 < len(root.Content); i += 2 {
		value := root.Content[i+1]
		switch root.Content[i].Value {
		case "title":
			tmpl.title = restore(scalarText(value))
		case "labels":
			tmpl.labels = parseListField(value, restore)
		case "assignees":
			tmpl.assignees = parseListField(value, restore)
		case "milestone":
			tmpl.milestone = restore(scalarText(value))
		}
	}

	return tmpl, nil
}

func splitFrontMatter(content string) (string, string, error) {
	lines := strings.SplitAfter(content, "\n")
	if !isDelimiterLine(lines[0]) {
		return "", "", fmt.Errorf("content does not start with front matter delimiter '---'")
	}

	for i := 1; i < len(lines); i++ {
		if isDelimiterLine(lines[i]) {
			return strings.Join(lines[1:i], ""), strings.Join(lines[i+1:], ""), nil
		}
	}

	return "", "", fmt.Errorf("invalid front matter format")
}

func isDelimiterLine(line string) bool {
	return strings.TrimRight(line, " \t\r\n") == frontMatterDelimiter
}

func scalarText(node *yaml.Node) string {
	if node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
		return ""
	}
	return node.Value
}

func parseListField(node *yaml.Node, restore func(string) string) listField {
	switch node.Kind {
	case yaml.ScalarNode:
		return listField{items: []string{restore(scalarText(node))}, splitOnComma: true}
	case yaml.SequenceNode:
		field := listField{}
		for _, item := range node.Content {
			if item.Kind == yaml.ScalarNode {
				field.items = append(field.items, restore(scalarText(item)))
			}
		}
		return field
	}
	return listField{}
}
