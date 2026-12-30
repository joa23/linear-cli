package cli

import "errors"

// errTeamRequired is returned when a team is required but not provided
var errTeamRequired = errors.New("--team is required (or run 'linear init' to set a default)")
