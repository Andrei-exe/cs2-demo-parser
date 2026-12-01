package rating

import "testing"

func TestComputeKnownValues(t *testing.T) {
	tests := []struct {
		name string
		in   Input
		want float64
	}{
		// Tare Pekarić on de_train (test_demo3): 34-9, 85% KAST, 2620 damage in 20 rounds
		{"train star", Input{Kills: 34, Deaths: 9, Assists: 2, KASTRounds: 17, Damage: 2620, Rounds: 20}, 2.34},
		// nekrash, same match: fewer kills but more damage and 95% KAST, almost the same rating
		{"train second", Input{Kills: 30, Deaths: 12, Assists: 5, KASTRounds: 19, Damage: 3060, Rounds: 20}, 2.25},
		{"no rounds", Input{Kills: 5, Deaths: 3, Damage: 500}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compute(tt.in); got != tt.want {
				t.Errorf("Compute(%+v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestComputeAveragePlayerIsAboutOne(t *testing.T) {
	// Average pro numbers per round: 0.68 KPR, 0.68 DPR, 0.13 APR, 72% KAST, 75 ADR
	avg := Input{Kills: 68, Deaths: 68, Assists: 13, KASTRounds: 72, Damage: 7500, Rounds: 100}

	if got := Compute(avg); got < 0.95 || got > 1.15 {
		t.Errorf("average player rating = %v, want about 1.0", got)
	}
}

// Each stat must push the rating the right way; a sign or field mix-up
// (e.g. DPR computed from damage) breaks at least one of these.
func TestComputeDirection(t *testing.T) {
	base := Input{Kills: 15, Deaths: 15, Assists: 3, KASTRounds: 14, Damage: 1500, Rounds: 20}
	r := Compute(base)

	more := func(name string, change func(*Input), wantHigher bool) {
		t.Helper()
		in := base
		change(&in)
		got := Compute(in)
		if wantHigher && got <= r {
			t.Errorf("more %s: rating %v, want above %v", name, got, r)
		}
		if !wantHigher && got >= r {
			t.Errorf("more %s: rating %v, want below %v", name, got, r)
		}
	}

	more("kills", func(in *Input) { in.Kills += 5 }, true)
	more("assists", func(in *Input) { in.Assists += 5 }, true)
	more("KAST rounds", func(in *Input) { in.KASTRounds += 3 }, true)
	more("damage", func(in *Input) { in.Damage += 500 }, true)
	more("deaths", func(in *Input) { in.Deaths += 5 }, false)
}
