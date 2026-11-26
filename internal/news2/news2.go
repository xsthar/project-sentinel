package news2

import (
	"errors"
	"math"
)

type Consciousness string

const (
	ConsciousnessAlert        Consciousness = "alert"
	ConsciousnessConfusion    Consciousness = "confusion"
	ConsciousnessVoice        Consciousness = "voice"
	ConsciousnessPain         Consciousness = "pain"
	ConsciousnessUnresponsive Consciousness = "unresponsive"
)

type SpO2Scale int

const (
	Scale1 SpO2Scale = 1
	Scale2 SpO2Scale = 2
)

type Risk string

const (
	RiskLow        Risk = "low"
	RiskLowMedium  Risk = "low_medium"
	RiskMedium     Risk = "medium"
	RiskHigh       Risk = "high"
	RiskIncomplete Risk = "incomplete"
)

type Input struct {
	RespirationRate *int
	SpO2            *int
	SpO2Scale       SpO2Scale
	OnOxygen        *bool
	SystolicBP      *int
	Pulse           *int
	Consciousness   *Consciousness
	Temperature     *float64
}

type Result struct {
	Total       int
	Scores      map[string]int
	SingleThree bool
	Missing     []string
	Complete    bool
	Risk        Risk
}

func Calculate(in Input) (Result, error) {
	if err := validate(in); err != nil {
		return Result{}, err
	}

	res := Result{Scores: map[string]int{}}

	add := func(name string, score int) {
		res.Scores[name] = score
		res.Total += score
		if score == 3 {
			res.SingleThree = true
		}
	}

	if in.RespirationRate == nil {
		res.Missing = append(res.Missing, "respiration_rate")
	} else {
		add("respiration_rate", scoreRespiration(*in.RespirationRate))
	}

	if in.SpO2 == nil {
		res.Missing = append(res.Missing, "spo2")
	} else if in.SpO2Scale == Scale2 {
		onOxygen := in.OnOxygen != nil && *in.OnOxygen
		add("spo2", scoreSpO2Scale2(*in.SpO2, onOxygen))
	} else {
		add("spo2", scoreSpO2Scale1(*in.SpO2))
	}

	if in.OnOxygen == nil {
		res.Missing = append(res.Missing, "air_or_oxygen")
	} else {
		add("air_or_oxygen", scoreAirOrOxygen(*in.OnOxygen))
	}

	if in.SystolicBP == nil {
		res.Missing = append(res.Missing, "systolic_bp")
	} else {
		add("systolic_bp", scoreSystolicBP(*in.SystolicBP))
	}

	if in.Pulse == nil {
		res.Missing = append(res.Missing, "pulse")
	} else {
		add("pulse", scorePulse(*in.Pulse))
	}

	if in.Consciousness == nil {
		res.Missing = append(res.Missing, "consciousness")
	} else {
		add("consciousness", scoreConsciousness(*in.Consciousness))
	}

	if in.Temperature == nil {
		res.Missing = append(res.Missing, "temperature")
	} else {
		add("temperature", scoreTemperature(*in.Temperature))
	}

	res.Complete = len(res.Missing) == 0
	res.Risk = riskFor(res.Total, res.SingleThree, res.Complete)
	return res, nil
}

func riskFor(total int, singleThree bool, complete bool) Risk {
	switch {
	case total >= 7:
		return RiskHigh
	case total >= 5:
		return RiskMedium
	case singleThree:
		return RiskLowMedium
	case !complete:
		return RiskIncomplete
	default:
		return RiskLow
	}
}

func scoreRespiration(rate int) int {
	switch {
	case rate <= 8:
		return 3
	case rate <= 11:
		return 1
	case rate <= 20:
		return 0
	case rate <= 24:
		return 2
	default:
		return 3
	}
}

func scoreSpO2Scale1(spo2 int) int {
	switch {
	case spo2 <= 91:
		return 3
	case spo2 <= 93:
		return 2
	case spo2 <= 95:
		return 1
	default:
		return 0
	}
}

func scoreSpO2Scale2(spo2 int, onOxygen bool) int {

	if onOxygen {
		switch {
		case spo2 >= 97:
			return 3
		case spo2 >= 95:
			return 2
		case spo2 >= 93:
			return 1
		}
	}
	switch {
	case spo2 <= 83:
		return 3
	case spo2 <= 85:
		return 2
	case spo2 <= 87:
		return 1
	default:
		return 0
	}
}

func scoreAirOrOxygen(onOxygen bool) int {
	if onOxygen {
		return 2
	}
	return 0
}

func scoreSystolicBP(bp int) int {
	switch {
	case bp <= 90:
		return 3
	case bp <= 100:
		return 2
	case bp <= 110:
		return 1
	case bp <= 219:
		return 0
	default:
		return 3
	}
}

func scorePulse(pulse int) int {
	switch {
	case pulse <= 40:
		return 3
	case pulse <= 50:
		return 1
	case pulse <= 90:
		return 0
	case pulse <= 110:
		return 1
	case pulse <= 130:
		return 2
	default:
		return 3
	}
}

func scoreConsciousness(c Consciousness) int {
	if c == ConsciousnessAlert {
		return 0
	}
	return 3
}

func scoreTemperature(temp float64) int {
	tenths := int(math.Round(temp * 10))
	switch {
	case tenths <= 350:
		return 3
	case tenths <= 360:
		return 1
	case tenths <= 380:
		return 0
	case tenths <= 390:
		return 1
	default:
		return 2
	}
}

func validate(in Input) error {
	if in.SpO2Scale != 0 && in.SpO2Scale != Scale1 && in.SpO2Scale != Scale2 {
		return errors.New("spo2 scale must be 1 or 2")
	}
	if in.RespirationRate != nil && *in.RespirationRate < 0 {
		return errors.New("respiration rate cannot be negative")
	}
	if in.SpO2 != nil && (*in.SpO2 < 0 || *in.SpO2 > 100) {
		return errors.New("spo2 must be between 0 and 100")
	}
	if in.SystolicBP != nil && *in.SystolicBP < 0 {
		return errors.New("systolic blood pressure cannot be negative")
	}
	if in.Pulse != nil && *in.Pulse < 0 {
		return errors.New("pulse cannot be negative")
	}
	if in.Temperature != nil && *in.Temperature <= 0 {
		return errors.New("temperature must be above 0")
	}
	if in.Consciousness != nil {
		switch *in.Consciousness {
		case ConsciousnessAlert, ConsciousnessConfusion, ConsciousnessVoice,
			ConsciousnessPain, ConsciousnessUnresponsive:
		default:
			return errors.New("consciousness must be alert, confusion, voice, pain or unresponsive")
		}
	}
	return nil
}
