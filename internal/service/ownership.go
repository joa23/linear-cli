package service

import (
	"fmt"
	"strings"

	"github.com/joa23/linear-cli/internal/format"
	"github.com/joa23/linear-cli/pkg/linear"
	"github.com/joa23/linear-cli/pkg/linear/core"
)

// Linear gives an issue two roles. The assignee is a person who owns the issue.
// The delegate is an agent who works on it. This file keeps the two apart.

// userResolver looks up a user by name, email, ID, or "me".
type userResolver interface {
	ResolveUserIdentifier(nameOrEmail string) (*linear.ResolvedUser, error)
}

// ownerResolver can also tell who owns the work of the logged-in agent.
type ownerResolver interface {
	userResolver
	AgentOwner() string
}

// isNobody reports whether the user typed "none" to mean an empty role.
func isNobody(name string) bool {
	return strings.EqualFold(name, core.NoUser)
}

// shellWord quotes a name that needs it, so that the hint can be pasted
func shellWord(name string) string {
	if strings.ContainsAny(name, " '") {
		return fmt.Sprintf("%q", name)
	}
	return name
}

// resolvePerson returns the ID of a person and rejects agents.
func resolvePerson(r userResolver, name string) (string, error) {
	user, err := r.ResolveUserIdentifier(name)
	if err != nil {
		return "", fmt.Errorf("failed to resolve user '%s': %w", name, err)
	}
	if user.IsApplication {
		return "", fmt.Errorf("'%s' is an agent and cannot be the assignee: use --delegate %s", name, shellWord(name))
	}
	return user.ID, nil
}

// resolveAgent returns the ID of an agent and rejects people.
func resolveAgent(r userResolver, name string) (string, error) {
	user, err := r.ResolveUserIdentifier(name)
	if err != nil {
		return "", fmt.Errorf("failed to resolve agent '%s': %w", name, err)
	}
	if !user.IsApplication {
		return "", fmt.Errorf("'%s' is a person and cannot be the delegate: use --assignee %s", name, shellWord(name))
	}
	return user.ID, nil
}

// defaultOwner returns who owns an issue that is delegated without an owner:
// the logged-in person, or the owner configured for the logged-in agent.
func defaultOwner(r ownerResolver) (string, error) {
	me, err := r.ResolveUserIdentifier("me")
	if err != nil {
		return "", fmt.Errorf("failed to find an owner for the issue: %w", err)
	}
	if !me.IsApplication {
		return me.ID, nil
	}
	if r.AgentOwner() == "" {
		return "", fmt.Errorf("the issue has no owner and this agent login has no owner configured: first run 'linear issues assign <issue> <person>'; with 'issues create' or 'issues update', add --assignee <person>")
	}
	return resolvePerson(r, r.AgentOwner())
}

// ownershipChange holds new values for both roles.
// nil means "do not change"; an empty string means "clear".
type ownershipChange struct {
	assigneeID *string
	delegateID *string
}

// resolveOwnership turns the requested names into a change for one issue.
// nil names were not requested. Delegating an issue that has no owner also
// sets an owner, unless the caller asked for none.
func resolveOwnership(r ownerResolver, assignee, delegate *string, hasOwner bool) (ownershipChange, error) {
	var change ownershipChange
	var err error

	if assignee != nil {
		if change.assigneeID, err = resolveRole(r, *assignee, resolvePerson); err != nil {
			return ownershipChange{}, err
		}
	}
	if delegate != nil {
		if change.delegateID, err = resolveRole(r, *delegate, resolveAgent); err != nil {
			return ownershipChange{}, err
		}
	}

	delegating := change.delegateID != nil && *change.delegateID != ""
	if delegating && assignee == nil && !hasOwner {
		owner, err := defaultOwner(r)
		if err != nil {
			return ownershipChange{}, err
		}
		change.assigneeID = &owner
	}
	return change, nil
}

// SetOwnership changes who owns an issue and which agent works on it, and
// nothing else. nil means "do not change"; "none" clears the role.
func (s *IssueService) SetOwnership(identifier string, assignee, delegate *string, outputType format.OutputType) (string, error) {
	issue, err := s.client.GetIssue(identifier)
	if err != nil {
		return "", fmt.Errorf("failed to get issue %s: %w", identifier, err)
	}
	change, err := resolveOwnership(s.client, assignee, delegate, issue.Assignee != nil)
	if err != nil {
		return "", err
	}
	updated, err := s.client.UpdateIssue(issue.ID, core.UpdateIssueInput{
		AssigneeID: change.assigneeID,
		DelegateID: change.delegateID,
	})
	if err != nil {
		return "", fmt.Errorf("failed to update issue: %w", err)
	}
	return s.formatter.RenderIssue(updated, format.VerbosityCompact, outputType), nil
}

// resolveRole resolves a name with the given lookup; "none" or "" clears the role.
func resolveRole(r userResolver, name string, lookup func(userResolver, string) (string, error)) (*string, error) {
	id := ""
	if name != "" && !isNobody(name) {
		var err error
		if id, err = lookup(r, name); err != nil {
			return nil, err
		}
	}
	return &id, nil
}

// applyOwnershipFilter adds the assignee and delegate filters to a search.
// Empty names add no filter; "none" finds issues where the role is empty.
func applyOwnershipFilter(r userResolver, assignee, delegate string, filters *core.IssueSearchFilters) error {
	var err error
	if filters.AssigneeID, err = resolveFilter(r, assignee, resolvePerson); err != nil {
		return err
	}
	filters.DelegateID, err = resolveFilter(r, delegate, resolveAgent)
	return err
}

func resolveFilter(r userResolver, name string, lookup func(userResolver, string) (string, error)) (string, error) {
	switch {
	case name == "":
		return "", nil
	case isNobody(name):
		return core.NoUser, nil
	default:
		return lookup(r, name)
	}
}

// optional returns nil for an empty string, so that it means "not requested".
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// valueOrEmpty returns the string, or "" for nil.
func valueOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
