package service

import (
	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/milestones"
)

// IssueServiceInterface defines the contract for issue operations
type IssueServiceInterface interface {
	Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Search(filters *SearchFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Create(input *CreateIssueInput, outputType format.OutputType) (string, error)
	Update(identifier string, input *UpdateIssueInput) (string, error)
	SetOwnership(identifier string, assignee, delegate *string, outputType format.OutputType) (string, error)
	ReplyToComment(issueIdentifier, parentCommentID, body string) (*core.Comment, error)
	AddReaction(targetID, emoji string) error
	GetIssueID(identifier string) (string, error)
}

// CycleServiceInterface defines the contract for cycle operations
type CycleServiceInterface interface {
	Get(cycleIDOrNumber string, teamID string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Search(filters *CycleFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Create(input *CreateCycleInput) (string, error)
	Analyze(input *AnalyzeInput, verbosity format.Verbosity, outputType format.OutputType) (string, error)
}

// ProjectServiceInterface defines the contract for project operations
type ProjectServiceInterface interface {
	Get(projectID string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Search(filters *ProjectFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Create(input *CreateProjectInput) (string, error)
	Update(projectID string, input *UpdateProjectInput) (string, error)
	ListLinks(in ProjectRef, outputType format.OutputType) (string, error)
	AddLink(in ProjectRef, url, label string) (*core.ProjectLink, error)
	DeleteLink(linkID string) error
	ListUpdates(in ProjectRef, limit int, after string, outputType format.OutputType) (string, error)
	PostUpdate(in ProjectRef, body, health string) (*core.ProjectUpdate, error)
	ListComments(in ProjectRef) ([]core.Comment, error)
	AddComment(in ProjectRef, body string) (*core.Comment, error)
}

// MilestoneServiceInterface defines the contract for milestone operations
type MilestoneServiceInterface interface {
	List(in ProjectRef, outputType format.OutputType) (string, error)
	Get(nameOrID string, in ProjectRef, outputType format.OutputType) (string, error)
	Create(in ProjectRef, fields milestones.Fields, outputType format.OutputType) (string, error)
	Update(nameOrID string, in ProjectRef, fields milestones.Fields, outputType format.OutputType) (string, error)
	Delete(nameOrID string, in ProjectRef) error
}

// SearchServiceInterface defines the contract for unified search
type SearchServiceInterface interface {
	Search(opts *SearchOptions, verbosity format.Verbosity, outputType format.OutputType) (string, error)
}

// TeamServiceInterface defines the contract for team operations
type TeamServiceInterface interface {
	Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	ListAll(verbosity format.Verbosity, outputType format.OutputType) (string, error)
	GetLabels(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	GetWorkflowStates(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
}

// UserServiceInterface defines the contract for user operations
type UserServiceInterface interface {
	GetViewer(verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Get(identifier string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Search(filters *UserFilters, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	ResolveByName(name string) (string, error)
}

// LabelServiceInterface defines the contract for label operations
type LabelServiceInterface interface {
	List(teamID string, verbosity format.Verbosity, outputType format.OutputType) (string, error)
	Create(input *core.CreateLabelInput) (string, error)
	Update(id string, input *core.UpdateLabelInput) (string, error)
	Delete(id string) (string, error)
}

// TaskExportServiceInterface defines the contract for task export operations
type TaskExportServiceInterface interface {
	Export(identifier string, outputFolder string, dryRun bool) (*ExportResult, error)
}

// Verify implementations satisfy interfaces (compile-time check)
var (
	_ IssueServiceInterface      = (*IssueService)(nil)
	_ CycleServiceInterface      = (*CycleService)(nil)
	_ ProjectServiceInterface    = (*ProjectService)(nil)
	_ SearchServiceInterface     = (*SearchService)(nil)
	_ TeamServiceInterface       = (*TeamService)(nil)
	_ UserServiceInterface       = (*UserService)(nil)
	_ LabelServiceInterface      = (*LabelService)(nil)
	_ TaskExportServiceInterface = (*TaskExportService)(nil)
	_ DocumentServiceInterface   = (*DocumentService)(nil)
	_ MilestoneServiceInterface  = (*MilestoneService)(nil)
)
