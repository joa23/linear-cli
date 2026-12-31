package format

import (
	"strings"

	"github.com/joa23/linear-cli/pkg/linear/core"
	"github.com/joa23/linear-cli/pkg/linear/cycles"
)

// cycleStatus returns a human-readable status for a cycle
func cycleStatus(cycle *core.Cycle) string {
	switch {
	case cycle.IsActive:
		return "Active"
	case cycle.IsFuture:
		return "Future"
	case cycle.IsPast:
		return "Past"
	case cycle.IsNext:
		return "Next"
	case cycle.IsPrevious:
		return "Previous"
	default:
		return "Unknown"
	}
}

// CycleAnalysisDTO is the JSON form of a cycle analysis. Points per cycle are
// "velocity"; the recommendation is how many points to plan.
type CycleAnalysisDTO struct {
	Team                 string             `json:"team"`
	Assignee             string             `json:"assignee,omitempty"`
	CyclesAnalyzed       int                `json:"cyclesAnalyzed"`
	AvgVelocity          float64            `json:"avgVelocity"`
	MedianVelocity       float64            `json:"medianVelocity"`
	VelocityStdDev       float64            `json:"velocityStdDev"`
	AvgCompletionRate    float64            `json:"avgCompletionRate"`
	AvgScopeCreepPercent float64            `json:"avgScopeCreepPercent"`
	AvgThroughput        float64            `json:"avgThroughput"`
	Recommendation       *RecommendationDTO `json:"recommendation,omitempty"`
	Cycles               []CycleMetricsDTO  `json:"cycles"`
}

// RecommendationDTO holds planned points for three levels of caution
type RecommendationDTO struct {
	Conservative float64 `json:"conservative"`
	Target       float64 `json:"target"`
	Optimistic   float64 `json:"optimistic"`
}

// CycleMetricsDTO is what happened in one cycle
type CycleMetricsDTO struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	StartsAt          string  `json:"startsAt"`
	EndsAt            string  `json:"endsAt"`
	InitialScope      int     `json:"initialScope"`
	FinalScope        int     `json:"finalScope"`
	CompletedScope    int     `json:"completedScope"`
	CompletionRate    float64 `json:"completionRate"`
	ScopeCreepPercent float64 `json:"scopeCreepPercent"`
	CompletedIssues   int     `json:"completedIssues"`
}

// RenderCycleAnalysis renders cycle analytics as text or JSON
func (f *Formatter) RenderCycleAnalysis(analysis *cycles.CycleAnalysis, teamName, assigneeName string, showRecommendation bool, outputType OutputType) string {
	if !outputType.IsJSON() {
		return f.CycleAnalysis(analysis, teamName, assigneeName, showRecommendation)
	}
	dto := CycleAnalysisDTO{
		Team:                 teamName,
		Assignee:             assigneeName,
		CyclesAnalyzed:       analysis.CycleCount,
		AvgVelocity:          analysis.AvgVelocity,
		MedianVelocity:       analysis.MedianVelocity,
		VelocityStdDev:       analysis.StdDevVelocity,
		AvgCompletionRate:    analysis.AvgCompletionRate,
		AvgScopeCreepPercent: analysis.AvgScopeCreepPercent,
		AvgThroughput:        analysis.AvgThroughput,
		Cycles:               make([]CycleMetricsDTO, 0, len(analysis.Metrics)),
	}
	if showRecommendation && analysis.CycleCount > 0 {
		dto.Recommendation = &RecommendationDTO{Conservative: analysis.P20Velocity, Target: analysis.MedianVelocity, Optimistic: analysis.P80Velocity}
	}
	for _, m := range analysis.Metrics {
		dto.Cycles = append(dto.Cycles, CycleMetricsDTO{
			ID: m.CycleID, Name: m.CycleName, StartsAt: m.StartDate, EndsAt: m.EndDate,
			InitialScope: m.InitialScope, FinalScope: m.FinalScope, CompletedScope: m.CompletedScope,
			CompletionRate: m.CompletionRate, ScopeCreepPercent: m.ScopeCreepPercent, CompletedIssues: m.CompletedIssues,
		})
	}
	return (&JSONRenderer{}).marshal(dto)
}

// CycleAnalysis formats cycle analytics data as text
func (f *Formatter) CycleAnalysis(analysis *cycles.CycleAnalysis, teamName, assigneeName string, showRecommendation bool) string {
	if analysis == nil {
		return "No cycle analysis data available."
	}

	var b strings.Builder

	// Header
	if assigneeName != "" {
		b.WriteString(fmtSprintf("CYCLE ANALYSIS: %s (%s)\n", assigneeName, teamName))
	} else {
		b.WriteString(fmtSprintf("CYCLE ANALYSIS: %s (Team)\n", teamName))
	}
	b.WriteString(line(50))
	b.WriteString("\n\n")

	// Summary section
	b.WriteString(fmtSprintf("Cycles Analyzed: %d\n", analysis.CycleCount))
	b.WriteString(fmtSprintf("Avg Velocity: %.1f points/cycle\n", analysis.AvgVelocity))
	b.WriteString(fmtSprintf("Completion Rate: %.1f%%\n", analysis.AvgCompletionRate))
	b.WriteString(fmtSprintf("Avg Scope Creep: %.1f%%\n", analysis.AvgScopeCreepPercent))
	b.WriteString(fmtSprintf("Throughput: %.1f issues/cycle\n", analysis.AvgThroughput))

	// Variability metrics
	b.WriteString("\nVARIABILITY\n")
	b.WriteString(line(30))
	b.WriteString("\n")
	b.WriteString(fmtSprintf("  Velocity StdDev: %.1f\n", analysis.StdDevVelocity))
	b.WriteString(fmtSprintf("  Median Velocity: %.1f\n", analysis.MedianVelocity))

	// Recommendation section
	if showRecommendation {
		b.WriteString("\nRECOMMENDATION\n")
		b.WriteString(line(30))
		b.WriteString("\n")
		b.WriteString(fmtSprintf("  Conservative: %.0f points (4 of 5 cycles reached this)\n", analysis.P20Velocity))
		b.WriteString(fmtSprintf("  Target: %.0f points (Median)\n", analysis.MedianVelocity))
		b.WriteString(fmtSprintf("  Optimistic: %.0f points (1 of 5 cycles reached this)\n", analysis.P80Velocity))
	}

	return b.String()
}
