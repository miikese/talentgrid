package handlers

import (
	"math"
	"testing"
	"time"
)

func validJob() jobInput {
	return jobInput{Title: "Frontend engineer", Description: "Build accessible tools for our community members.", Responsibilities: "Build and test accessible interfaces.", Requirements: "Experience with HTML, CSS and JavaScript.", Location: "Otukpo", WorkStyle: "hybrid", EmploymentType: "full-time", ExperienceLevel: "mid", SectorID: 1, SalaryCurrency: "NGN", SalaryPeriod: "monthly"}
}
func TestJobValidation(t *testing.T) {
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	if err := func() error { j := validJob(); j.Deadline = "2026-10-13"; return j.validate(now) }(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*jobInput){func(j *jobInput) { j.Requirements = "short" }, func(j *jobInput) { j.WorkStyle = "anywhere" }, func(j *jobInput) { j.Deadline = "2026-10-12" }, func(j *jobInput) { j.Deadline = "2026-02-30" }, func(j *jobInput) { j.SalaryCurrency = "FAKE" }, func(j *jobInput) { a, b := 100.0, 50.0; j.SalaryMin = &a; j.SalaryMax = &b }, func(j *jobInput) { n := math.NaN(); j.SalaryMin = &n }} {
		j := validJob()
		change(&j)
		if j.validate(now) == nil {
			t.Fatalf("accepted invalid job %#v", j)
		}
	}
}
func TestApplicationTransitions(t *testing.T) {
	for _, pair := range [][2]string{{"applied", "shortlisted"}, {"shortlisted", "interview"}, {"interview", "offered"}, {"applied", "rejected"}} {
		if !applicationTransition(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
	for _, pair := range [][2]string{{"withdrawn", "shortlisted"}, {"offered", "applied"}, {"rejected", "interview"}, {"applied", "offered"}} {
		if applicationTransition(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
}
func TestApplicationURLs(t *testing.T) {
	for _, u := range []string{"https://example.com/cv", ""} {
		if !publicURL(u) {
			t.Fatal(u)
		}
	}
	for _, u := range []string{"javascript:alert(1)", "http://example.com", "https://user:password@example.com", "https://example.com/a\n"} {
		if publicURL(u) {
			t.Fatal("accepted unsafe URL", u)
		}
	}
}
