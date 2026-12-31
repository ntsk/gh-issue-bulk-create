package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ntsk/gh-issue-bulk-create/internal/csv"
	"github.com/ntsk/gh-issue-bulk-create/internal/github"
	"github.com/ntsk/gh-issue-bulk-create/internal/template"
	"github.com/ntsk/gh-issue-bulk-create/pkg/models"
)

const requestInterval = time.Second

// CommandLineOptions holds the command line options
type CommandLineOptions struct {
	templateFile string
	csvFile      string
	dryRun       bool
	repo         string
	showHelp     bool
}

type app struct {
	stdin     io.Reader
	stdout    io.Writer
	stderr    io.Writer
	newClient func() (github.ClientInterface, error)
	sleep     func(time.Duration)
}

func printHelp(w io.Writer) {
	helpText := `Usage: gh issue-bulk-create [options]

Create multiple GitHub issues in bulk using a template file and CSV data.

Options:
  --template FILE       Path to the template markdown file (required)
  --csv FILE            Path to the CSV file containing data (required)
  --repo OWNER/REPO     Target repository (default: current repository)
  --dry-run             Only show the content of issues without creating them
  -h, --help            Show this help message

Examples:
  gh issue-bulk-create --template sample-template.md --csv sample-data.csv
  gh issue-bulk-create --template sample-template.md --csv sample-data.csv --repo owner/repo
  gh issue-bulk-create --template sample-template.md --csv sample-data.csv --dry-run
`
	fmt.Fprintln(w, helpText)
}

func parseFlags() CommandLineOptions {
	opts := CommandLineOptions{}

	fs := flag.NewFlagSet("gh-issue-bulk-create", flag.ExitOnError)

	fs.StringVar(&opts.templateFile, "template", "", "")
	fs.StringVar(&opts.csvFile, "csv", "", "")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "")
	fs.StringVar(&opts.repo, "repo", "", "")
	fs.BoolVar(&opts.showHelp, "help", false, "")
	fs.BoolVar(&opts.showHelp, "h", false, "")

	fs.Usage = func() { printHelp(os.Stderr) }

	// Check for -h or --help in arguments
	for _, arg := range os.Args[1:] {
		if arg == "-h" || arg == "--help" {
			opts.showHelp = true
			break
		}
	}

	// Parse flags
	fs.Parse(os.Args[1:])

	return opts
}

func main() {
	// Parse command line arguments
	opts := parseFlags()

	// Show help and exit
	if opts.showHelp {
		printHelp(os.Stdout)
		os.Exit(0)
	}

	a := &app{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		newClient: func() (github.ClientInterface, error) {
			return github.NewClient()
		},
		sleep: time.Sleep,
	}

	os.Exit(a.run(opts))
}

func (a *app) run(opts CommandLineOptions) int {
	// Check required arguments
	if opts.templateFile == "" || opts.csvFile == "" {
		fmt.Fprintln(a.stderr, "Error: Both template file and CSV file must be specified")
		printHelp(a.stderr)
		return 1
	}

	// Initialize components
	csvParser := csv.NewParser()
	templateRenderer := template.NewRenderer()
	templateParser := template.NewParser()

	// Read template file
	tmplContent, err := os.ReadFile(opts.templateFile)
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to read template file: %v\n", err)
		return 1
	}

	// Parse template front matter before any data is filled in
	issueTemplate, err := templateParser.ParseTemplate(string(tmplContent))
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to parse issue template: %v\n", err)
		return 1
	}

	// Extract variables from template
	templateVars := templateRenderer.ExtractVariables(string(tmplContent))

	// Read CSV file
	records, headers, err := csvParser.Parse(opts.csvFile)
	if err != nil {
		// Provide more user-friendly error messages for CSV validation errors
		if errors.Is(err, csv.ErrEmptyFile) {
			fmt.Fprintf(a.stderr, "Error: The CSV file '%s' is empty. Please add headers and data.\n", opts.csvFile)
		} else if errors.Is(err, csv.ErrEmptyHeader) {
			fmt.Fprintf(a.stderr, "Error: CSV validation failed: %v\n", err)
			fmt.Fprintln(a.stderr, "All columns in the CSV file must have headers. Please check your CSV file.")
		} else if errors.Is(err, csv.ErrDuplicateHeader) {
			fmt.Fprintf(a.stderr, "Error: CSV validation failed: %v\n", err)
			fmt.Fprintln(a.stderr, "Each column in the CSV file must have a unique header. Please check your CSV file.")
		} else {
			fmt.Fprintf(a.stderr, "Failed to read CSV file: %v\n", err)
		}
		return 1
	}

	if len(records) == 0 {
		fmt.Fprintf(a.stderr, "Error: The CSV file '%s' has no data rows. Nothing to create.\n", opts.csvFile)
		return 1
	}

	// Validate headers against template variables
	warnings, err := csvParser.ValidateHeadersAgainstTemplate(headers, templateVars)
	if err != nil {
		fmt.Fprintf(a.stderr, "Error: Failed to validate CSV headers: %v\n", err)
		return 1
	}

	if len(warnings) > 0 {
		fmt.Fprintln(a.stdout, "Validation warnings:")
		hasMissingVariables := false
		for _, warning := range warnings {
			fmt.Fprintln(a.stdout, " -", warning)
			if strings.Contains(warning, "missing from CSV headers") {
				hasMissingVariables = true
			}
		}

		if hasMissingVariables {
			fmt.Fprintln(a.stdout, "These missing variables will be left empty in the generated issues.")
			fmt.Fprintln(a.stdout, "Do you want to continue? (y/N)")
			if !a.confirm() {
				fmt.Fprintln(a.stdout, "Aborted.")
				return 0
			}
		}
	}

	// Map records to data maps and render every issue before creating any
	dataMaps := csvParser.MapRecords(records, headers)
	issues := make([]*models.Issue, 0, len(dataMaps))
	var emptyTitleRows []int
	for i, data := range dataMaps {
		issue := templateRenderer.RenderIssue(issueTemplate, data)
		if issue.Title == "" {
			emptyTitleRows = append(emptyTitleRows, i+1)
		}
		issues = append(issues, issue)
	}

	if opts.dryRun {
		return a.dryRun(opts, issues, emptyTitleRows)
	}

	if len(emptyTitleRows) > 0 {
		a.reportEmptyTitles(emptyTitleRows)
		fmt.Fprintln(a.stderr, "No issues were created.")
		return 1
	}

	// Initialize GitHub client
	githubClient, err := a.newClient()
	if err != nil {
		fmt.Fprintf(a.stderr, "Failed to initialize GitHub API client: %v\n", err)
		return 1
	}

	// Determine repository
	targetRepo := opts.repo
	if targetRepo == "" {
		// If not specified as a flag, try to get from current directory
		targetRepo, err = githubClient.GetCurrentRepository()
		if err != nil {
			fmt.Fprintf(a.stderr, "Failed to determine repository: %v\n", err)
			fmt.Fprintln(a.stderr, "Please specify the repository using --repo option or run in a git repository")
			return 1
		}
	}

	fmt.Fprintf(a.stdout, "Target repository: %s\n", targetRepo)

	// Check rate limit before creating issues
	rateLimit, err := githubClient.GetRateLimit()
	if err != nil {
		fmt.Fprintf(a.stderr, "Warning: Failed to check rate limit: %v\n", err)
	} else {
		fmt.Fprintf(a.stdout, "Current rate limit: %d remaining out of %d\n",
			rateLimit.Rate.Remaining, rateLimit.Rate.Limit)

		resetTime := time.Unix(int64(rateLimit.Rate.Reset), 0)
		fmt.Fprintf(a.stdout, "Reset time: %s (in %s)\n",
			resetTime.Format(time.RFC3339),
			time.Until(resetTime).Round(time.Minute))

		issueCount := len(issues)
		if rateLimit.Rate.Remaining < issueCount {
			fmt.Fprintf(a.stdout, "Warning: Not enough rate limit remaining (%d) for %d issues\n",
				rateLimit.Rate.Remaining, issueCount)
			fmt.Fprintf(a.stdout, "You may hit the rate limit during execution.\n")
			fmt.Fprintf(a.stdout, "Do you want to continue? (y/N): ")
			if !a.confirm() {
				fmt.Fprintln(a.stdout, "Aborted.")
				return 0
			}
		} else {
			fmt.Fprintf(a.stdout, "Rate limit looks sufficient for %d issues\n", issueCount)
		}
	}

	// Create issues
	failed := 0
	for i, issue := range issues {
		if i > 0 {
			a.sleep(requestInterval)
		}

		response, err := githubClient.CreateIssue(issue, targetRepo)
		if err != nil {
			failed++
			fmt.Fprintf(a.stderr, "Failed to create issue for data row %d (%s): %v\n", i+1, issue.Title, err)
			continue
		}
		fmt.Fprintf(a.stdout, "Issue #%d created: %s\n", response.Number, response.URL)
	}

	if failed > 0 {
		fmt.Fprintf(a.stderr, "%d of %d issues failed\n", failed, len(issues))
		return 1
	}

	return 0
}

func (a *app) dryRun(opts CommandLineOptions, issues []*models.Issue, emptyTitleRows []int) int {
	targetRepo := opts.repo
	if targetRepo == "" {
		githubClient, err := a.newClient()
		if err == nil {
			targetRepo, err = githubClient.GetCurrentRepository()
		}
		if err != nil {
			fmt.Fprintf(a.stderr, "Warning: Failed to determine repository: %v\n", err)
		}
	}

	if targetRepo != "" {
		fmt.Fprintf(a.stdout, "Target repository: %s\n", targetRepo)
	}

	for _, issue := range issues {
		fmt.Fprintln(a.stdout, "==== Issue Content ====")
		fmt.Fprintf(a.stdout, "Title: %s\n", issue.Title)
		fmt.Fprintf(a.stdout, "Labels: %v\n", issue.Labels)
		fmt.Fprintf(a.stdout, "Assignees: %v\n", issue.Assignees)
		fmt.Fprintf(a.stdout, "Milestone: %s\n", issue.Milestone)
		fmt.Fprintf(a.stdout, "Body:\n%s\n", issue.Body)
		fmt.Fprintln(a.stdout, "=====================")
	}

	if len(emptyTitleRows) > 0 {
		a.reportEmptyTitles(emptyTitleRows)
		return 1
	}

	return 0
}

func (a *app) reportEmptyTitles(rows []int) {
	for _, row := range rows {
		fmt.Fprintf(a.stderr, "Error: data row %d: title is empty\n", row)
	}
}

func (a *app) confirm() bool {
	var response string
	fmt.Fscanln(a.stdin, &response)
	response = strings.ToLower(strings.TrimSpace(response))
	return response == "y" || response == "yes"
}
