package service

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"project_tracker/internal/domain"
)

var statuses = []string{"Belum mulai", "Berjalan", "Berisiko", "Terlambat", "Selesai", "Ditunda"}
var divisions = []string{"Product", "UI/UX", "Programmer", "QA", "Lainnya"}

type ValidationError struct{ Field, Message string }

func (e *ValidationError) Error() string  { return e.Field + ": " + e.Message }
func invalid(field, message string) error { return &ValidationError{field, message} }
func text(field, s string, max int, required bool) error {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return invalid(field, "must contain valid text without NUL characters")
	}
	if required && strings.TrimSpace(s) == "" {
		return invalid(field, "is required")
	}
	if utf8.RuneCountInString(s) > max {
		return invalid(field, fmt.Sprintf("must contain at most %d characters", max))
	}
	return nil
}
func date(field, value string, required bool) error {
	if value == "" && !required {
		return nil
	}
	if parsed, err := time.Parse(time.DateOnly, value); err != nil || parsed.Year() < 1 || parsed.Format(time.DateOnly) != value {
		return invalid(field, "must be a valid YYYY-MM-DD date")
	}
	return nil
}
func Status(s string) bool { return slices.Contains(statuses, s) }

func Project(p *domain.ProjectInput) error {
	if p.ParentProjectID != nil && !domain.ValidID(*p.ParentProjectID) {
		return invalid("parent_project_id", "must be a UUID or null")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Client = strings.TrimSpace(p.Client)
	for _, v := range []struct {
		field, value string
		max          int
		required     bool
	}{
		{"nama", p.Name, 200, true}, {"klien", p.Client, 200, false}, {"catatan", p.Notes, 10000, false},
	} {
		if err := text(v.field, v.value, v.max, v.required); err != nil {
			return err
		}
	}
	if err := date("mulai", p.StartDate, true); err != nil {
		return err
	}
	if err := date("selesai", p.EndDate, true); err != nil {
		return err
	}
	if p.EndDate < p.StartDate {
		return invalid("selesai", "must be on or after mulai")
	}
	if !Status(p.Status) {
		return invalid("status", "must be an existing tracker status")
	}
	return nil
}
func Person(p *domain.PersonInput) error {
	if p.JabatanID != nil && !domain.ValidID(*p.JabatanID) {
		return invalid("jabatan_id", "must be a UUID or null")
	}
	p.Name = strings.TrimSpace(p.Name)
	for _, v := range []struct {
		field, value string
		max          int
		required     bool
	}{
		{"nama", p.Name, 200, true}, {"divisi", p.Division, 100, false}, {"skill", p.Skills, 2000, false}, {"catatan", p.Notes, 10000, false},
	} {
		if err := text(v.field, v.value, v.max, v.required); err != nil {
			return err
		}
	}
	return nil
}
func Stakeholder(p *domain.StakeholderInput) error {
	p.Name = strings.TrimSpace(p.Name)
	if !slices.Contains([]string{"BOD", "Klien", "Internal", "Lainnya"}, p.Role) {
		return invalid("peran", "must be BOD, Klien, Internal, or Lainnya")
	}
	for _, v := range []struct {
		field, value string
		max          int
		required     bool
	}{
		{"nama", p.Name, 200, true}, {"fokus", p.Focus, 10000, false}, {"gaya", p.Style, 10000, false}, {"kanal", p.Channel, 200, false}, {"frekuensi", p.Frequency, 100, false}, {"format", p.Format, 10000, false},
	} {
		if err := text(v.field, v.value, v.max, v.required); err != nil {
			return err
		}
	}
	return nil
}

// Stage validates a full replacement. Completion dates are normalized inside the
// repository transaction, after locking the owning project and existing stage.
func Stage(p *domain.StageInput) error {
	p.Name = strings.TrimSpace(p.Name)
	if err := text("nama", p.Name, 200, true); err != nil {
		return err
	}
	if err := text("catatan", p.Notes, 10000, false); err != nil {
		return err
	}
	if !slices.Contains(divisions, p.Division) {
		return invalid("divisi", "must be an existing tracker division")
	}
	if p.Weight < 1 || p.Weight > 10 {
		return invalid("bobot", "must be between 1 and 10")
	}
	if err := date("target", p.Target, false); err != nil {
		return err
	}
	if err := date("doneAt", p.DoneAt, false); err != nil {
		return err
	}
	if !slices.Contains([]string{"", "plane"}, p.Source) {
		return invalid("src", "must be empty or plane")
	}
	if p.AssigneeIDs == nil {
		p.AssigneeIDs = []string{}
	}
	return IDs("assignee_ids", p.AssigneeIDs)
}
func IDs(field string, ids []string) error {
	if len(ids) > 1000 {
		return invalid(field, "must contain at most 1000 entries")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !domain.ValidID(id) || seen[id] {
			return invalid(field, "must contain unique UUIDs")
		}
		seen[id] = true
	}
	return nil
}
func Members(members []domain.Member) error {
	if len(members) > 1000 {
		return invalid("members", "must contain at most 1000 entries")
	}
	seen := map[string]bool{}
	single := map[string]bool{}
	for _, m := range members {
		if !domain.ValidID(m.PersonID) {
			return invalid("person_id", "must be a UUID")
		}
		if !slices.Contains([]string{"pic", "apic", "prog", "uiux", "qa", "lain"}, m.Role) {
			return invalid("role", "must be pic, apic, prog, uiux, qa, or lain")
		}
		key := fmt.Sprintf("%s:%s", m.PersonID, m.Role)
		if seen[key] {
			return invalid("members", "contains a duplicate person/role pair")
		}
		seen[key] = true
		if m.Role == "pic" || m.Role == "apic" {
			if single[m.Role] {
				return invalid("members", "permits at most one PIC and one assistant")
			}
			single[m.Role] = true
		}
		if err := text("label", m.Label, 200, false); err != nil {
			return err
		}
	}
	return nil
}
func RACI(items []domain.RACIAssignment) error {
	if len(items) > 1000 {
		return invalid("assignments", "must contain at most 1000 entries")
	}
	seen := map[string]bool{}
	for _, r := range items {
		if !slices.Contains([]string{"scope", "chg", "dsg", "rpt", "esk", "uat", "bast", "kom"}, r.Activity) {
			return invalid("activity", "is unknown")
		}
		if !slices.Contains([]string{"R", "A", "C", "I"}, r.Value) {
			return invalid("value", "must be R, A, C, or I")
		}
		key := r.Activity + ":" + r.Subject
		switch r.Subject {
		case "pic":
			if r.StakeholderID != nil {
				return invalid("stakeholder_id", "must be omitted for the PIC role")
			}
		case "stakeholder":
			if r.StakeholderID == nil || !domain.ValidID(*r.StakeholderID) {
				return invalid("stakeholder_id", "must be a UUID for a stakeholder subject")
			}
			key += fmt.Sprint(*r.StakeholderID)
		default:
			return invalid("subject", "must be pic or stakeholder")
		}
		if seen[key] {
			return invalid("assignments", "contains a duplicate activity/subject pair")
		}
		seen[key] = true
	}
	return nil
}
