package cli

// Flag descriptions - centralized to ensure consistency across commands
const (
	// TeamFlagDescription is the standard description for the --team flag
	TeamFlagDescription = "Team ID or key (uses .linear.yaml default)"

	// ProjectFlagDescription is the standard description for the --project flag
	ProjectFlagDescription = "Project name or UUID (uses .linear.yaml default)"

	// AssigneeFlagDescription and DelegateFlagDescription keep Linear's two
	// roles apart: a person owns an issue, an agent works on it
	AssigneeFlagDescription = "Person who owns the issue: name, email, 'me' or 'none'"
	DelegateFlagDescription = "Agent who works on the issue: name, 'me' (when logged in as an agent) or 'none'"
)
