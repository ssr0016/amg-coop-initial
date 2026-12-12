package rest

import (
	"testing"
	"time"
)

func TestReturnWindowBoundary(t *testing.T) {
	collected := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	deadline := returnDeadline("completed", "cod", &collected, time.Hour)
	for _, tc := range []struct {
		name     string
		at       time.Time
		eligible bool
	}{
		{"before collection", collected.Add(-time.Microsecond), false},
		{"at collection", collected, true},
		{"before deadline", deadline.Add(-time.Microsecond), true},
		{"at deadline", *deadline, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := beforeReturnDeadline(tc.at, &collected, deadline); got != tc.eligible {
				t.Fatalf("eligibility = %v, want %v", got, tc.eligible)
			}
		})
	}
	if returnDeadline("completed", "cod", &collected, 0) != nil ||
		returnDeadline("confirmed", "cod", &collected, time.Hour) != nil ||
		returnDeadline("completed", "cod", nil, time.Hour) != nil {
		t.Fatal("ineligible order has a return deadline")
	}
}
