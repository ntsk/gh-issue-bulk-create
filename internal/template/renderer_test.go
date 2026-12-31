package template

import (
	"reflect"
	"sort"
	"testing"
)

func TestExtractVariables(t *testing.T) {
	testCases := []struct {
		name     string
		template string
		expected []string
	}{
		{
			name:     "Simple template",
			template: "Hello, {{name}}!",
			expected: []string{"name"},
		},
		{
			name:     "Multiple variables",
			template: "{{greeting}}, {{name}}!",
			expected: []string{"greeting", "name"},
		},
		{
			name:     "Duplicate variables",
			template: "{{name}}, {{name}}!",
			expected: []string{"name"},
		},
		{
			name:     "Variables with whitespace",
			template: "{{ name }}, {{ greeting }}!",
			expected: []string{"name", "greeting"},
		},
		{
			name: "Markdown template with frontmatter",
			template: `---
title: "{{title}}"
labels: {{label1}}, {{label2}}
---
## Description
{{description}}
## Steps
{{steps}}`,
			expected: []string{"title", "label1", "label2", "description", "steps"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			renderer := NewRenderer()
			result := renderer.ExtractVariables(tc.template)

			// Sort both slices for comparison
			sort.Strings(result)
			sort.Strings(tc.expected)

			if !reflect.DeepEqual(result, tc.expected) {
				t.Errorf("Expected variables %v, got %v", tc.expected, result)
			}
		})
	}
}

func TestRender(t *testing.T) {
	// Test cases
	testCases := []struct {
		name     string
		template string
		data     map[string]string
		expected string
	}{
		{
			name:     "Simple template",
			template: "Hello, {{name}}!",
			data:     map[string]string{"name": "World"},
			expected: "Hello, World!",
		},
		{
			name:     "Multiple variables",
			template: "{{greeting}}, {{name}}!",
			data:     map[string]string{"greeting": "Hello", "name": "World"},
			expected: "Hello, World!",
		},
		{
			name:     "Missing variable",
			template: "Hello, {{name}}! Today is {{day}}.",
			data:     map[string]string{"name": "World"},
			expected: "Hello, World! Today is .",
		},
		{
			name:     "Multiline template",
			template: "Title: {{title}}\nDescription: {{description}}",
			data:     map[string]string{"title": "Test", "description": "This is a test"},
			expected: "Title: Test\nDescription: This is a test",
		},
		{
			name:     "Variables with whitespace",
			template: "{{ greeting }}, {{name }}!",
			data:     map[string]string{"greeting": "Hello", "name": "World"},
			expected: "Hello, World!",
		},
		{
			name:     "Variable names with hyphen and space",
			template: "{{my-var}} {{os version}}",
			data:     map[string]string{"my-var": "a", "os version": "b"},
			expected: "a b",
		},
		{
			name:     "Unclosed braces are left as is",
			template: "Hello, {{name!",
			data:     map[string]string{"name": "World"},
			expected: "Hello, {{name!",
		},
		{
			name:     "Value containing variable syntax is not expanded again",
			template: "{{a}} {{b}}",
			data:     map[string]string{"a": "{{b}}", "b": "{{a}}"},
			expected: "{{b}} {{a}}",
		},
		{
			name:     "Value containing template actions is inserted literally",
			template: "{{code}}",
			data:     map[string]string{"code": "{{ if .X }}$1 %s{{ end }}"},
			expected: "{{ if .X }}$1 %s{{ end }}",
		},
		{
			name:     "Nil data",
			template: "Hello, {{name}}!",
			data:     nil,
			expected: "Hello, !",
		},
	}

	// Run test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			renderer := NewRenderer()
			result := renderer.Render(tc.template, tc.data)

			if result != tc.expected {
				t.Errorf("Expected '%s', got '%s'", tc.expected, result)
			}
		})
	}
}
