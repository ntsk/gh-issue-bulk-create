package csv

import (
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidateHeadersAgainstTemplate(t *testing.T) {
	testCases := []struct {
		name          string
		headers       []string
		templateVars  []string
		expectWarning bool
		warningSubstr string
	}{
		{
			name:          "All headers match template variables",
			headers:       []string{"title", "description", "steps"},
			templateVars:  []string{"title", "description", "steps"},
			expectWarning: false,
		},
		{
			name:          "Missing headers",
			headers:       []string{"title", "description"},
			templateVars:  []string{"title", "description", "steps"},
			expectWarning: true,
			warningSubstr: "missing from CSV headers",
		},
		{
			name:          "Extra headers",
			headers:       []string{"title", "description", "steps", "extra"},
			templateVars:  []string{"title", "description", "steps"},
			expectWarning: true,
			warningSubstr: "not used in the template",
		},
		{
			name:          "Both missing and extra headers",
			headers:       []string{"title", "extra1", "extra2"},
			templateVars:  []string{"title", "description", "steps"},
			expectWarning: true,
			warningSubstr: "missing from CSV headers",
		},
		{
			name:          "Empty headers list",
			headers:       []string{},
			templateVars:  []string{"title", "description"},
			expectWarning: false, // This will return an error, not a warning
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parser := NewParser()
			warnings, err := parser.ValidateHeadersAgainstTemplate(tc.headers, tc.templateVars)

			if len(tc.headers) == 0 {
				if err == nil {
					t.Error("Expected error for empty headers, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if tc.expectWarning {
				if len(warnings) == 0 {
					t.Error("Expected warnings, but got none")
				} else {
					foundExpectedWarning := false
					for _, warning := range warnings {
						if strings.Contains(warning, tc.warningSubstr) {
							foundExpectedWarning = true
							break
						}
					}
					if !foundExpectedWarning {
						t.Errorf("Expected warning containing '%s', but not found in %v", tc.warningSubstr, warnings)
					}
				}
			} else {
				if len(warnings) > 0 {
					t.Errorf("Did not expect warnings, but got: %v", warnings)
				}
			}
		})
	}
}

func TestParse(t *testing.T) {
	// Create a temporary CSV file for testing
	tmpFile, err := os.CreateTemp("", "test-*.csv")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	// Write test data to the CSV file
	writer := csv.NewWriter(tmpFile)
	testData := [][]string{
		{"header1", "header2", "header3"},
		{"value1", "value2", "value3"},
		{"value4", "value5", "value6"},
	}
	if err := writer.WriteAll(testData); err != nil {
		t.Fatalf("Failed to write to CSV file: %v", err)
	}
	writer.Flush()
	tmpFile.Close()

	// Test the Parse function
	parser := NewParser()
	records, headers, err := parser.Parse(tmpFile.Name())
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Check headers
	expectedHeaders := testData[0]
	if !reflect.DeepEqual(headers, expectedHeaders) {
		t.Errorf("Expected headers %v, got %v", expectedHeaders, headers)
	}

	// Check records
	expectedRecords := testData[1:]
	if !reflect.DeepEqual(records, expectedRecords) {
		t.Errorf("Expected records %v, got %v", expectedRecords, records)
	}
}

func TestParseEmptyFile(t *testing.T) {
	// Create an empty temporary CSV file for testing
	tmpFile, err := os.CreateTemp("", "empty-test-*.csv")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	// Test the Parse function with empty file
	parser := NewParser()
	_, _, err = parser.Parse(tmpFile.Name())

	// Should return error for empty file
	if err == nil {
		t.Error("Expected error for empty file, but got nil")
	}

	if !strings.Contains(err.Error(), "CSV file is empty") {
		t.Errorf("Expected error message to contain 'CSV file is empty', got: %v", err)
	}
}

func TestParseEmptyHeaders(t *testing.T) {
	// Create a temporary CSV file with empty headers
	tmpFile, err := os.CreateTemp("", "empty-headers-*.csv")
	if err != nil {
		t.Fatalf("Failed to create temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	// Write a file with an empty header column
	content := "header1,,header3\nvalue1,value2,value3"
	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("Failed to write to CSV file: %v", err)
	}
	tmpFile.Close()

	// Test the Parse function with empty header
	parser := NewParser()
	_, _, err = parser.Parse(tmpFile.Name())

	// Should return error for empty header
	if err == nil {
		t.Error("Expected error for empty header, but got nil")
	}

	if !strings.Contains(err.Error(), "empty header found at column") {
		t.Errorf("Expected error message to contain 'empty header found at column', got: %v", err)
	}
}

func TestMapRecords(t *testing.T) {
	// Test data
	headers := []string{"header1", "header2", "header3"}
	records := [][]string{
		{"value1", "value2", "value3"},
		{"value4", "value5", "value6"},
	}

	// Expected mapped records
	expected := []map[string]string{
		{
			"header1": "value1",
			"header2": "value2",
			"header3": "value3",
		},
		{
			"header1": "value4",
			"header2": "value5",
			"header3": "value6",
		},
	}

	// Test the MapRecords function
	parser := NewParser()
	result := parser.MapRecords(records, headers)

	// Check result
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("Expected mapped records %v, got %v", expected, result)
	}
}

func TestMapRecordsWithMissingValues(t *testing.T) {
	// Test data with missing values
	headers := []string{"header1", "header2", "header3"}
	records := [][]string{
		{"value1", "value2"}, // Missing value for header3
		{"value4"},           // Missing values for header2 and header3
	}

	// Expected mapped records
	expected := []map[string]string{
		{
			"header1": "value1",
			"header2": "value2",
			// header3 is missing
		},
		{
			"header1": "value4",
			// header2 and header3 are missing
		},
	}

	// Test the MapRecords function
	parser := NewParser()
	result := parser.MapRecords(records, headers)

	// Check result
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("Expected mapped records %v, got %v", expected, result)
	}
}

func writeCSV(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("Failed to write CSV file: %v", err)
	}
	return path
}

func TestParseHeaderNormalization(t *testing.T) {
	testCases := []struct {
		name            string
		content         string
		expectedHeaders []string
		expectedRecords [][]string
	}{
		{
			name:            "UTF-8 BOM is ignored",
			content:         "\ufefftitle,body\nHello,World\n",
			expectedHeaders: []string{"title", "body"},
			expectedRecords: [][]string{{"Hello", "World"}},
		},
		{
			name:            "UTF-8 BOM before quoted header",
			content:         "\ufeff\"title\",body\nHello,World\n",
			expectedHeaders: []string{"title", "body"},
			expectedRecords: [][]string{{"Hello", "World"}},
		},
		{
			name:            "Whitespace around headers is trimmed",
			content:         "title , body\n Hello , World \n",
			expectedHeaders: []string{"title", "body"},
			expectedRecords: [][]string{{" Hello ", " World "}},
		},
		{
			name:            "Header only",
			content:         "title,body\n",
			expectedHeaders: []string{"title", "body"},
			expectedRecords: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			records, headers, err := NewParser().Parse(writeCSV(t, tc.content))
			if err != nil {
				t.Fatalf("Expected no error, got: %v", err)
			}
			if !reflect.DeepEqual(headers, tc.expectedHeaders) {
				t.Errorf("Expected headers %q, got %q", tc.expectedHeaders, headers)
			}
			if !reflect.DeepEqual(records, tc.expectedRecords) {
				t.Errorf("Expected records %q, got %q", tc.expectedRecords, records)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	testCases := []struct {
		name            string
		content         string
		expectedError   error
		expectedMessage string
	}{
		{
			name:            "Empty file",
			content:         "",
			expectedError:   ErrEmptyFile,
			expectedMessage: "CSV file is empty",
		},
		{
			name:            "File with only a BOM",
			content:         "\ufeff",
			expectedError:   ErrEmptyFile,
			expectedMessage: "CSV file is empty",
		},
		{
			name:            "Empty header in second column",
			content:         "title,,body\na,b,c\n",
			expectedError:   ErrEmptyHeader,
			expectedMessage: "empty header found at column B",
		},
		{
			name:            "Whitespace-only header",
			content:         "title,  \na,b\n",
			expectedError:   ErrEmptyHeader,
			expectedMessage: "empty header found at column B",
		},
		{
			name:            "Empty header beyond column Z",
			content:         "a,b,c,d,e,f,g,h,i,j,k,l,m,n,o,p,q,r,s,t,u,v,w,x,y,z,aa,\n",
			expectedError:   ErrEmptyHeader,
			expectedMessage: "empty header found at column AB",
		},
		{
			name:            "Duplicate header",
			content:         "title,body,title\na,b,c\n",
			expectedError:   ErrDuplicateHeader,
			expectedMessage: "duplicate header \"title\" found at column C",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := NewParser().Parse(writeCSV(t, tc.content))
			if err == nil {
				t.Fatal("Expected error, got nil")
			}
			if !errors.Is(err, tc.expectedError) {
				t.Errorf("Expected error %v, got %v", tc.expectedError, err)
			}
			if !strings.Contains(err.Error(), tc.expectedMessage) {
				t.Errorf("Expected error message to contain %q, got %q", tc.expectedMessage, err.Error())
			}
		})
	}
}

func TestColumnName(t *testing.T) {
	testCases := map[int]string{0: "A", 1: "B", 25: "Z", 26: "AA", 27: "AB", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"}

	for index, expected := range testCases {
		if got := columnName(index); got != expected {
			t.Errorf("Expected column name %q for index %d, got %q", expected, index, got)
		}
	}
}
