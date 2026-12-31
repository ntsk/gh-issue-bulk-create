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

const maxMergeDepth = 10

type listItem struct {
	text         string
	splitOnComma bool
}

type IssueTemplate struct {
	title     string
	labels    []listItem
	assignees []listItem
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

	fields := make(map[string]*yaml.Node)
	collectFields(root, fields, 0)

	if value, ok := fields["title"]; ok {
		tmpl.title = restore(scalarText(value))
	}
	if value, ok := fields["labels"]; ok {
		tmpl.labels = parseListField(value, restore)
	}
	if value, ok := fields["assignees"]; ok {
		tmpl.assignees = parseListField(value, restore)
	}
	if value, ok := fields["milestone"]; ok {
		tmpl.milestone = restore(scalarText(value))
	}

	return tmpl, nil
}

func resolveAlias(node *yaml.Node) *yaml.Node {
	for depth := 0; node.Kind == yaml.AliasNode && node.Alias != nil && depth < maxMergeDepth; depth++ {
		node = node.Alias
	}
	return node
}

func collectFields(node *yaml.Node, fields map[string]*yaml.Node, depth int) {
	node = resolveAlias(node)
	if node.Kind != yaml.MappingNode || depth > maxMergeDepth {
		return
	}

	explicit := make(map[string]*yaml.Node)
	var merges []*yaml.Node
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], resolveAlias(node.Content[i+1])
		if key.Tag != "!!merge" {
			explicit[key.Value] = value
			continue
		}
		if value.Kind == yaml.SequenceNode {
			merges = append(merges, value.Content...)
		} else {
			merges = append(merges, value)
		}
	}

	for name, value := range explicit {
		if _, exists := fields[name]; !exists {
			fields[name] = value
		}
	}
	for _, merge := range merges {
		collectFields(merge, fields, depth+1)
	}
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

func parseListField(node *yaml.Node, restore func(string) string) []listItem {
	switch node.Kind {
	case yaml.ScalarNode:
		return []listItem{{text: restore(scalarText(node)), splitOnComma: true}}
	case yaml.SequenceNode:
		flow := node.Style&yaml.FlowStyle != 0
		var items []listItem
		for _, item := range node.Content {
			plain := item.Kind == yaml.ScalarNode && item.Style == 0
			if item = resolveAlias(item); item.Kind == yaml.ScalarNode {
				items = append(items, listItem{text: restore(scalarText(item)), splitOnComma: flow && plain})
			}
		}
		return items
	}
	return nil
}
