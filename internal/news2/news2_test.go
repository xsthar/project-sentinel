package news2

import "testing"

func ptr[T any](v T) *T {
	return &v
}

func normalInput() Input {
	return Input{
		RespirationRate: ptr(16),
		SpO2:            ptr(98),
		OnOxygen:        ptr(false),
		SystolicBP:      ptr(120),
		Pulse:           ptr(70),
		Consciousness:   ptr(ConsciousnessAlert),
		Temperature:     ptr(37.0),
	}
}

func TestScoreRespiration(t *testing.T) {
	tests := map[int]int{
		0: 3, 8: 3, 9: 1, 11: 1, 12: 0, 20: 0, 21: 2, 24: 2, 25: 3, 30: 3,
	}
	for reading, want := range tests {
		if got := scoreRespiration(reading); got != want {
			t.Errorf("respiration %d: got %d, want %d", reading, got, want)
		}
	}
}

func TestScoreSpO2Scale1(t *testing.T) {
	tests := map[int]int{
		85: 3, 91: 3, 92: 2, 93: 2, 94: 1, 95: 1, 96: 0, 100: 0,
	}
	for reading, want := range tests {
		if got := scoreSpO2Scale1(reading); got != want {
			t.Errorf("spo2 scale 1, %d: got %d, want %d", reading, got, want)
		}
	}
}

func TestScoreSpO2Scale2(t *testing.T) {
	tests := []struct {
		spo2     int
		onOxygen bool
		want     int
	}{
		{80, false, 3}, {83, false, 3}, {83, true, 3},
		{84, false, 2}, {85, false, 2},
		{86, false, 1}, {87, false, 1},
		{88, false, 0}, {92, false, 0}, {88, true, 0}, {92, true, 0},
		{93, false, 0}, {97, false, 0}, {100, false, 0},
		{93, true, 1}, {94, true, 1},
		{95, true, 2}, {96, true, 2},
		{97, true, 3}, {100, true, 3},
	}
	for _, tc := range tests {
		if got := scoreSpO2Scale2(tc.spo2, tc.onOxygen); got != tc.want {
			t.Errorf("spo2 scale 2, %d, oxygen=%v: got %d, want %d",
				tc.spo2, tc.onOxygen, got, tc.want)
		}
	}
}

func TestScoreAirOrOxygen(t *testing.T) {
	if got := scoreAirOrOxygen(false); got != 0 {
		t.Errorf("air: got %d, want 0", got)
	}
	if got := scoreAirOrOxygen(true); got != 2 {
		t.Errorf("oxygen: got %d, want 2", got)
	}
}

func TestScoreSystolicBP(t *testing.T) {
	tests := map[int]int{
		60: 3, 90: 3, 91: 2, 100: 2, 101: 1, 110: 1, 111: 0, 219: 0, 220: 3, 250: 3,
	}
	for reading, want := range tests {
		if got := scoreSystolicBP(reading); got != want {
			t.Errorf("systolic %d: got %d, want %d", reading, got, want)
		}
	}
}

func TestScorePulse(t *testing.T) {
	tests := map[int]int{
		30: 3, 40: 3, 41: 1, 50: 1, 51: 0, 90: 0, 91: 1, 110: 1, 111: 2, 130: 2, 131: 3, 160: 3,
	}
	for reading, want := range tests {
		if got := scorePulse(reading); got != want {
			t.Errorf("pulse %d: got %d, want %d", reading, got, want)
		}
	}
}

func TestScoreTemperature(t *testing.T) {
	tests := map[float64]int{
		34.0: 3, 35.0: 3, 35.1: 1, 36.0: 1, 36.1: 0, 38.0: 0, 38.1: 1, 39.0: 1, 39.1: 2, 41.0: 2,
	}
	for reading, want := range tests {
		if got := scoreTemperature(reading); got != want {
			t.Errorf("temperature %.1f: got %d, want %d", reading, got, want)
		}
	}
}

func TestScoreConsciousness(t *testing.T) {
	if got := scoreConsciousness(ConsciousnessAlert); got != 0 {
		t.Errorf("alert: got %d, want 0", got)
	}
	others := []Consciousness{
		ConsciousnessConfusion, ConsciousnessVoice, ConsciousnessPain, ConsciousnessUnresponsive,
	}
	for _, c := range others {
		if got := scoreConsciousness(c); got != 3 {
			t.Errorf("%s: got %d, want 3", c, got)
		}
	}
}

func TestCalculateRiskLevels(t *testing.T) {
	tests := []struct {
		name            string
		change          func(in *Input)
		wantTotal       int
		wantRisk        Risk
		wantSingleThree bool
	}{
		{"all normal", func(in *Input) {}, 0, RiskLow, false},
		{"on oxygen adds 2", func(in *Input) { in.OnOxygen = ptr(true) }, 2, RiskLow, false},
		{"single 3, total 3", func(in *Input) { in.SystolicBP = ptr(85) }, 3, RiskLowMedium, true},
		{"single 3, total 4", func(in *Input) {
			in.SystolicBP = ptr(85)
			in.Temperature = ptr(38.5)
		}, 4, RiskLowMedium, true},
		{"total 5", func(in *Input) {
			in.RespirationRate = ptr(22)
			in.Pulse = ptr(120)
			in.Temperature = ptr(38.5)
		}, 5, RiskMedium, false},
		{"total 5 including a single 3", func(in *Input) {
			in.SystolicBP = ptr(85)
			in.RespirationRate = ptr(22)
		}, 5, RiskMedium, true},
		{"total 7", func(in *Input) {
			in.RespirationRate = ptr(22)
			in.Pulse = ptr(115)
			in.SystolicBP = ptr(95)
			in.Temperature = ptr(38.5)
		}, 7, RiskHigh, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := normalInput()
			tc.change(&in)

			res, err := Calculate(in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Total != tc.wantTotal {
				t.Errorf("total: got %d, want %d", res.Total, tc.wantTotal)
			}
			if res.Risk != tc.wantRisk {
				t.Errorf("risk: got %s, want %s", res.Risk, tc.wantRisk)
			}
			if res.SingleThree != tc.wantSingleThree {
				t.Errorf("single three: got %v, want %v", res.SingleThree, tc.wantSingleThree)
			}
			if !res.Complete {
				t.Errorf("expected a complete result")
			}
		})
	}
}

func TestSpO2Scale2OnlyWhenSet(t *testing.T) {
	in := normalInput()
	in.SpO2 = ptr(89)

	res, err := Calculate(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Scores["spo2"] != 3 {
		t.Errorf("scale 1, 89%%: got %d, want 3", res.Scores["spo2"])
	}

	in.SpO2Scale = Scale2
	res, err = Calculate(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Scores["spo2"] != 0 {
		t.Errorf("scale 2, 89%%: got %d, want 0", res.Scores["spo2"])
	}
}

func TestMissingReadingsAreFlagged(t *testing.T) {
	res, err := Calculate(Input{Pulse: ptr(70)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Complete {
		t.Errorf("result should not be complete")
	}
	if len(res.Missing) != 6 {
		t.Errorf("missing: got %d items, want 6", len(res.Missing))
	}
	if res.Risk != RiskIncomplete {
		t.Errorf("risk: got %s, want %s", res.Risk, RiskIncomplete)
	}
}

func TestTriggerStillRaisedWhenReadingsMissing(t *testing.T) {
	res, err := Calculate(Input{SystolicBP: ptr(85)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Complete {
		t.Errorf("result should not be complete")
	}
	if res.Risk != RiskLowMedium {
		t.Errorf("risk: got %s, want %s", res.Risk, RiskLowMedium)
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	bad := ConsciousnessUnresponsive + "x"
	tests := []struct {
		name   string
		change func(in *Input)
	}{
		{"negative respiration", func(in *Input) { in.RespirationRate = ptr(-1) }},
		{"spo2 above 100", func(in *Input) { in.SpO2 = ptr(101) }},
		{"negative systolic", func(in *Input) { in.SystolicBP = ptr(-5) }},
		{"negative pulse", func(in *Input) { in.Pulse = ptr(-5) }},
		{"zero temperature", func(in *Input) { in.Temperature = ptr(0.0) }},
		{"unknown consciousness", func(in *Input) { in.Consciousness = &bad }},
		{"scale 3", func(in *Input) { in.SpO2Scale = SpO2Scale(3) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := normalInput()
			tc.change(&in)
			if _, err := Calculate(in); err == nil {
				t.Errorf("expected an error, got none")
			}
		})
	}
}
