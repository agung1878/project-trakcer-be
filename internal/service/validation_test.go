package service

import (
	"strings"
	"testing"

	"project_tracker/internal/domain"
)

func TestProjectRejectsInvalidDatesAndStatus(t *testing.T) {
	valid := domain.ProjectInput{Name: " Contoh ", StartDate: "2027-01-01", EndDate: "2027-02-01", Status: "Berjalan"}
	cases := []struct {
		name   string
		change func(*domain.ProjectInput)
	}{
		{"nonpositive parent", func(p *domain.ProjectInput) { id := "not-a-uuid"; p.ParentProjectID = &id }},
		{"negative parent", func(p *domain.ProjectInput) { id := ""; p.ParentProjectID = &id }},
		{"missing name", func(p *domain.ProjectInput) { p.Name = "  " }},
		{"invalid calendar date", func(p *domain.ProjectInput) { p.StartDate = "2027-02-30" }},
		{"reversed range", func(p *domain.ProjectInput) { p.EndDate = "2026-12-31" }},
		{"unknown status", func(p *domain.ProjectInput) { p.Status = "done" }},
		{"oversized notes", func(p *domain.ProjectInput) { p.Notes = strings.Repeat("a", 10001) }},
		{"NUL text", func(p *domain.ProjectInput) { p.Client = "a\x00b" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := valid
			tc.change(&p)
			if err := Project(&p); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	if err := Project(&valid); err != nil || valid.Name != "Contoh" {
		t.Fatalf("normalization failed: %+v, %v", valid, err)
	}
}
func TestStageCompletionPreservesHistoryAndClearsOnReopen(t *testing.T) {
	old := domain.StageInput{Done: true, DoneAt: "2027-01-04"}
	for _, tc := range []struct {
		name     string
		input    domain.StageInput
		previous *domain.StageInput
		want     string
	}{
		{"new completion", domain.StageInput{Done: true}, nil, "2027-01-05"},
		{"edit completed stage", domain.StageInput{Done: true}, &old, "2027-01-04"},
		{"explicit completion date", domain.StageInput{Done: true, DoneAt: "2027-01-02"}, &old, "2027-01-02"},
		{"reopen", domain.StageInput{Done: false, DoneAt: "2027-01-04"}, &old, ""},
		{"unknown legacy date", domain.StageInput{Done: true}, &domain.StageInput{Done: true}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			domain.NormalizeCompletion(&tc.input, tc.previous, "2027-01-05")
			if tc.input.DoneAt != tc.want {
				t.Fatalf("got %q, want %q", tc.input.DoneAt, tc.want)
			}
		})
	}
}
func TestStageAndAssignmentValidation(t *testing.T) {
	input := domain.StageInput{Name: "QA", Division: "QA", Weight: 2, AssigneeIDs: []string{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000001"}}
	if err := Stage(&input); err == nil {
		t.Fatal("accepted duplicate assignees")
	}
	input.AssigneeIDs = nil
	input.Weight = 0
	if err := Stage(&input); err == nil {
		t.Fatal("accepted zero weight")
	}
	input.Weight = 2
	input.Target = "2027-02-29"
	if err := Stage(&input); err == nil {
		t.Fatal("accepted invalid target date")
	}
	if err := Members([]domain.Member{{PersonID: "00000000-0000-4000-8000-000000000001", Role: "pic"}, {PersonID: "00000000-0000-4000-8000-000000000002", Role: "pic"}}); err == nil {
		t.Fatal("accepted two PICs")
	}
	if err := Members([]domain.Member{{PersonID: "00000000-0000-4000-8000-000000000001", Role: "pic"}, {PersonID: "00000000-0000-4000-8000-000000000001", Role: "qa"}}); err != nil {
		t.Fatal(err)
	}
	id := "00000000-0000-4000-8000-000000000002"
	if err := RACI([]domain.RACIAssignment{{Activity: "scope", Subject: "pic", StakeholderID: &id, Value: "A"}}); err == nil {
		t.Fatal("accepted stakeholder ID for PIC")
	}
	if err := RACI([]domain.RACIAssignment{{Activity: "scope", Subject: "pic", Value: "A"}, {Activity: "scope", Subject: "stakeholder", StakeholderID: &id, Value: "A"}}); err != nil {
		t.Fatalf("multiple A values should remain valid: %v", err)
	}
}
