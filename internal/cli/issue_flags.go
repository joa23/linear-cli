package cli

import (
	"fmt"
	"strconv"

	"github.com/joa23/linear-cli/internal/service"
	"github.com/joa23/linear-cli/pkg/linear"
	paginationutil "github.com/joa23/linear-cli/pkg/linear/pagination"
	"github.com/spf13/cobra"
)

// issueFilterFlags are the filters that `issues list` and `search` share
type issueFilterFlags struct {
	team, project, milestone                  string
	state, priority, cycle                    string
	assignee, delegate                        string
	labels, excludeLabels                     string
	sortBy                                    string
	createdSince, createdAfter, createdBefore string
	completedAfter, completedBefore           string
	page                                      pageFlags
}

func (f *issueFilterFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVarP(&f.team, "team", "t", "", TeamFlagDescription)
	flags.StringVarP(&f.project, "project", "P", "", ProjectFlagDescription)
	flags.StringVarP(&f.milestone, "milestone", "m", "", "Filter by project milestone (name or ID)")
	flags.StringVar(&f.state, "state", "", "Filter by workflow state (comma-separated, e.g., 'Backlog,Todo,In Progress')")
	flags.StringVar(&f.priority, "priority", "", "Filter by priority: 0-4 or none/urgent/high/normal/low")
	flags.StringVarP(&f.assignee, "assignee", "a", "", AssigneeFlagDescription)
	flags.StringVar(&f.delegate, "delegate", "", DelegateFlagDescription)
	flags.StringVarP(&f.cycle, "cycle", "c", "", "Filter by cycle (number, 'current', or 'next')")
	flags.StringVarP(&f.labels, "labels", "l", "", "Filter by labels (comma-separated)")
	flags.StringVarP(&f.excludeLabels, "exclude-labels", "L", "", "Exclude issues with these labels (comma-separated)")
	flags.StringVar(&f.createdSince, "created-since", "", "Filter to issues created in the last duration (e.g. 24h, 7d, 2w)")
	flags.StringVar(&f.createdAfter, "created-after", "", "Filter to issues created at/after ISO-8601 timestamp")
	flags.StringVar(&f.createdBefore, "created-before", "", "Filter to issues created at/before ISO-8601 timestamp")
	flags.StringVar(&f.completedAfter, "completed-after", "", "Filter to issues completed at/after ISO-8601 timestamp")
	flags.StringVar(&f.completedBefore, "completed-before", "", "Filter to issues completed at/before ISO-8601 timestamp")
	f.page.register(cmd, 10)
}

// filters converts the flags, using the folder's default team and project
func (f *issueFilterFlags) filters() (*service.SearchFilters, error) {
	limit, err := validateAndNormalizeLimit(f.page.limit)
	if err != nil {
		return nil, err
	}
	priority, err := optionalPriority(f.priority)
	if err != nil {
		return nil, err
	}
	createdSince, err := parseCreatedSince(f.createdSince)
	if err != nil {
		return nil, err
	}
	filters := &service.SearchFilters{
		TeamID:          firstNonEmpty(f.team, GetDefaultTeam()),
		ProjectID:       firstNonEmpty(f.project, GetDefaultProject()),
		MilestoneID:     f.milestone,
		StateIDs:        parseCommaSeparated(f.state),
		Priority:        priority,
		AssigneeID:      f.assignee,
		DelegateID:      f.delegate,
		CycleID:         f.cycle,
		LabelIDs:        parseCommaSeparated(f.labels),
		ExcludeLabelIDs: parseCommaSeparated(f.excludeLabels),
		CreatedAfter:    firstNonEmpty(f.createdAfter, createdSince),
		CreatedBefore:   f.createdBefore,
		CompletedAfter:  f.completedAfter,
		CompletedBefore: f.completedBefore,
		Limit:           limit,
		After:           f.page.after,
	}
	switch f.sortBy {
	case "":
	case "created", "updated":
		filters.OrderBy = paginationutil.MapSortField(f.sortBy)
	default:
		return nil, fmt.Errorf("invalid --sort '%s': use created or updated", f.sortBy)
	}
	return filters, nil
}

// issueFieldFlags are the fields that `issues create` and `issues update` share
type issueFieldFlags struct {
	team, project, parent  string
	milestone              string
	description            string
	state, priority, cycle string
	labels                 string
	assignee, delegate     string
	dueDate                string
	dependsOn, blockedBy   string
	attachFiles            []string
}

func (f *issueFieldFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVarP(&f.description, "description", "d", "", "Issue description (use - for stdin)")
	flags.StringVarP(&f.state, "state", "s", "", "Workflow state name (e.g., 'In Progress', 'Backlog')")
	flags.StringVarP(&f.priority, "priority", "p", "", "Priority: 0-4 or none/urgent/high/normal/low")
	flags.StringVarP(&f.cycle, "cycle", "c", "", "Cycle number or name (e.g., 'current', 'next'), or 'none'")
	flags.StringVarP(&f.project, "project", "P", "", ProjectFlagDescription+", or 'none'")
	flags.StringVarP(&f.milestone, "milestone", "m", "", "Milestone of the project (name or ID), or 'none'")
	flags.StringVarP(&f.assignee, "assignee", "a", "", AssigneeFlagDescription)
	flags.StringVar(&f.delegate, "delegate", "", DelegateFlagDescription)
	flags.StringVar(&f.dueDate, "due", "", "Due date YYYY-MM-DD, or 'none'")
	flags.StringVar(&f.parent, "parent", "", "Parent issue ID (for sub-issues), or 'none'")
	flags.StringVar(&f.dependsOn, "depends-on", "", "Comma-separated issue IDs this depends on")
	flags.StringVar(&f.blockedBy, "blocked-by", "", "Comma-separated issue IDs blocking this")
	flags.StringArrayVar(&f.attachFiles, "attach", nil, "Embed file as inline image in body (repeatable); for sidebar cards use: attachments create")
}

// body returns the description text, after it uploads any attached files
func (f *issueFieldFlags) body(client *linear.Client) (string, error) {
	text, err := getDescriptionFromFlagOrStdin(f.description)
	if err != nil {
		return "", fmt.Errorf("failed to read description: %w", err)
	}
	return uploadAndAppendAttachments(client, text, f.attachFiles)
}

// issueCreateFlags are the flags of `issues create`
type issueCreateFlags struct {
	issueFieldFlags
	estimate float64
}

func (f *issueCreateFlags) register(cmd *cobra.Command) {
	f.issueFieldFlags.register(cmd)
	cmd.Flags().StringVarP(&f.team, "team", "t", "", TeamFlagDescription)
	cmd.Flags().StringVarP(&f.labels, "labels", "l", "", "Comma-separated label names/IDs")
	cmd.Flags().Float64VarP(&f.estimate, "estimate", "e", 0, "Story points estimate")
}

// input converts the flags. It checks everything before it uploads files.
func (f *issueCreateFlags) input(title string, client *linear.Client) (*service.CreateIssueInput, error) {
	team, err := teamOrDefault(f.team)
	if err != nil {
		return nil, err
	}
	priority, err := optionalPriority(f.priority)
	if err != nil {
		return nil, err
	}
	body, err := f.body(client)
	if err != nil {
		return nil, err
	}
	input := &service.CreateIssueInput{
		Title:       title,
		TeamID:      team,
		Description: body,
		StateID:     f.state,
		Priority:    priority,
		LabelIDs:    parseCommaSeparated(f.labels),
		CycleID:     f.cycle,
		ProjectID:   firstNonEmpty(f.project, GetDefaultProject()),
		MilestoneID: f.milestone,
		AssigneeID:  f.assignee,
		DelegateID:  f.delegate,
		DueDate:     f.dueDate,
		ParentID:    f.parent,
		DependsOn:   parseCommaSeparated(f.dependsOn),
		BlockedBy:   parseCommaSeparated(f.blockedBy),
	}
	if f.estimate > 0 {
		input.Estimate = &f.estimate
	}
	return input, nil
}

// issueUpdateFlags are the flags of `issues update`
type issueUpdateFlags struct {
	issueFieldFlags
	title                   string
	estimate                string
	addLabels, removeLabels string
}

func (f *issueUpdateFlags) register(cmd *cobra.Command) {
	f.issueFieldFlags.register(cmd)
	cmd.Flags().StringVarP(&f.team, "team", "t", "", "Move the issue to this team (ID or key)")
	cmd.Flags().StringVarP(&f.title, "title", "T", "", "Update issue title")
	cmd.Flags().StringVarP(&f.estimate, "estimate", "e", "", "Update story points estimate")
	cmd.Flags().StringVarP(&f.labels, "labels", "l", "", "Replace ALL labels (comma-separated), or 'none' to remove all")
	cmd.Flags().StringVar(&f.addLabels, "add-labels", "", "Add labels without removing existing ones (comma-separated)")
	cmd.Flags().StringVar(&f.removeLabels, "remove-labels", "", "Remove specific labels without affecting others (comma-separated)")
}

// isEmpty reports whether the user asked for no change at all
func (f *issueUpdateFlags) isEmpty() bool {
	return len(f.attachFiles) == 0 && firstNonEmpty(
		f.team, f.project, f.milestone, f.parent, f.description, f.state, f.priority, f.cycle, f.labels,
		f.assignee, f.delegate, f.dueDate, f.dependsOn, f.blockedBy,
		f.title, f.estimate, f.addLabels, f.removeLabels) == ""
}

// input converts the flags; a field that was not given stays nil, which means
// "do not change". It checks everything before it uploads files.
func (f *issueUpdateFlags) input(client *linear.Client) (*service.UpdateIssueInput, error) {
	if f.isEmpty() {
		return nil, fmt.Errorf("no updates specified. Use flags like --state, --priority, etc")
	}
	if f.labels != "" && (f.addLabels != "" || f.removeLabels != "") {
		return nil, fmt.Errorf("--labels cannot be combined with --add-labels or --remove-labels. Use --labels to replace all labels, or --add-labels/--remove-labels for incremental changes")
	}
	priority, err := optionalPriority(f.priority)
	if err != nil {
		return nil, err
	}
	estimate, err := optionalNumber(f.estimate)
	if err != nil {
		return nil, fmt.Errorf("invalid estimate: %w", err)
	}
	body, err := f.body(client)
	if err != nil {
		return nil, err
	}
	return &service.UpdateIssueInput{
		Title:          optionalString(f.title),
		Description:    optionalString(body),
		StateID:        optionalString(f.state),
		Priority:       priority,
		Estimate:       estimate,
		LabelIDs:       parseCommaSeparated(f.labels),
		AddLabelIDs:    parseCommaSeparated(f.addLabels),
		RemoveLabelIDs: parseCommaSeparated(f.removeLabels),
		CycleID:        optionalString(f.cycle),
		ProjectID:      optionalString(f.project), // never the folder's default: that would move the issue
		MilestoneID:    optionalString(f.milestone),
		AssigneeID:     optionalString(f.assignee),
		DelegateID:     optionalString(f.delegate),
		DueDate:        optionalString(f.dueDate),
		ParentID:       optionalString(f.parent),
		TeamID:         optionalString(f.team), // as with the project
		DependsOn:      parseCommaSeparated(f.dependsOn),
		BlockedBy:      parseCommaSeparated(f.blockedBy),
	}, nil
}

// firstNonEmpty returns the first value that is not empty, or ""
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// optionalString returns nil for a flag that was not given
func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// optionalPriority parses a priority; nil means the flag was not given
func optionalPriority(value string) (*int, error) {
	if value == "" {
		return nil, nil
	}
	priority, err := parsePriority(value)
	if err != nil {
		return nil, err
	}
	return &priority, nil
}

// optionalNumber parses a number; nil means the flag was not given
func optionalNumber(value string) (*float64, error) {
	if value == "" {
		return nil, nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil, err
	}
	return &number, nil
}
