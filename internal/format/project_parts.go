package format

import (
	"math"
	"strings"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

// This file renders the parts of a project: milestones, links and updates.

// milestoneJSON is a milestone in JSON output
type milestoneJSON struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	TargetDate  *string        `json:"targetDate"`
	Status      string         `json:"status"`
	Progress    float64        `json:"progress"` // 0 to 1
	Project     *ProjectRefDTO `json:"project"`
}

func milestoneToJSON(milestone *core.ProjectMilestone) milestoneJSON {
	out := milestoneJSON{
		ID:          milestone.ID,
		Name:        milestone.Name,
		Description: milestone.Description,
		TargetDate:  milestone.TargetDate,
		Status:      milestone.Status,
		Progress:    milestone.Progress,
	}
	if milestone.Project != nil {
		out.Project = &ProjectRefDTO{ID: milestone.Project.ID, Name: milestone.Project.Name}
	}
	return out
}

// milestoneLine shows a milestone in one line: Beta [next] 40% due 2026-08-01
func milestoneLine(milestone *core.ProjectMilestone) string {
	text := milestone.Name
	if milestone.Status != "" {
		text += " [" + milestone.Status + "]"
	}
	text += fmtSprintf(" %.0f%%", math.Floor(milestone.Progress*100))
	if milestone.TargetDate != nil {
		text += " due " + formatDate(*milestone.TargetDate)
	}
	return text
}

// RenderMilestone shows one milestone
func (f *Formatter) RenderMilestone(milestone *core.ProjectMilestone, outputType OutputType) string {
	if outputType.IsJSON() {
		return (&JSONRenderer{}).marshal(milestoneToJSON(milestone))
	}
	lines := []string{milestoneLine(milestone), "  ID: " + milestone.ID}
	if milestone.Project != nil {
		lines = append(lines, "  Project: "+milestone.Project.Name)
	}
	if milestone.Description != "" {
		lines = append(lines, "", milestone.Description)
	}
	return strings.Join(lines, "\n")
}

// RenderMilestoneList shows the milestones of a project
func (f *Formatter) RenderMilestoneList(milestones []core.ProjectMilestone, outputType OutputType) string {
	if outputType.IsJSON() {
		return marshalList(milestones, milestoneToJSON)
	}
	return writeList("MILESTONES", "No milestones found.", milestones, nil, func(milestone *core.ProjectMilestone) string {
		return milestoneLine(milestone) + "\n"
	})
}

// projectLinkJSON is a link in JSON output
type projectLinkJSON struct {
	ID        string      `json:"id"`
	URL       string      `json:"url"`
	Label     string      `json:"label"`
	CreatedAt string      `json:"createdAt"`
	Creator   *UserRefDTO `json:"creator"`
}

// RenderProjectLinks shows the links in a project's resources
func (f *Formatter) RenderProjectLinks(links []core.ProjectLink, outputType OutputType) string {
	if outputType.IsJSON() {
		return marshalList(links, func(link *core.ProjectLink) projectLinkJSON {
			return projectLinkJSON{link.ID, link.URL, link.Label, link.CreatedAt, userRef(link.Creator)}
		})
	}
	return writeList("LINKS", "No links found.", links, nil, func(link *core.ProjectLink) string {
		return fmtSprintf("%s\n  %s\n  ID: %s\n", link.Label, link.URL, link.ID)
	})
}

// projectUpdateJSON is a status update in JSON output
type projectUpdateJSON struct {
	ID        string      `json:"id"`
	Health    string      `json:"health"`
	Body      string      `json:"body"`
	URL       string      `json:"url"`
	CreatedAt string      `json:"createdAt"`
	User      *UserRefDTO `json:"user"`
}

// RenderProjectUpdates shows the status updates of a project
func (f *Formatter) RenderProjectUpdates(updates []core.ProjectUpdate, outputType OutputType, page *Pagination) string {
	f.noteMore("updates", outputType, page)
	if outputType.IsJSON() {
		return marshalList(updates, func(update *core.ProjectUpdate) projectUpdateJSON {
			return projectUpdateJSON{update.ID, update.Health, update.Body, update.URL, update.CreatedAt, userRef(update.User)}
		})
	}
	return writeList("UPDATES", "No updates found.", updates, page, func(update *core.ProjectUpdate) string {
		author := "Unknown"
		if update.User != nil {
			author = update.User.Name
		}
		text := strings.ReplaceAll(strings.TrimSpace(update.Body), "\n", "\n  ")
		return fmtSprintf("%s (%s) [%s]:\n  %s\n\n", author, formatDate(update.CreatedAt), update.Health, text)
	})
}

func userRef(user *core.User) *UserRefDTO {
	if user == nil {
		return nil
	}
	return &UserRefDTO{ID: user.ID, Name: user.Name, DisplayName: user.DisplayName}
}

// marshalList writes a list as JSON; an empty list is "[]"
func marshalList[T, J any](items []T, convert func(*T) J) string {
	out := make([]J, len(items))
	for i := range items {
		out[i] = convert(&items[i])
	}
	return (&JSONRenderer{}).marshal(out)
}
