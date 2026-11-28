package domain

// Status rates a day's end balance on its workspace's balance scale.
type Status string

// The day statuses, from the best to the worst (§4.9 as amended by the balance scale design).
const (
	StatusComfortable Status = "comfortable"
	StatusOK          Status = "ok"
	StatusLow         Status = "low"
	StatusNegative    Status = "negative"
	StatusCritical    Status = "critical"
)

// BalanceScale holds a workspace's three lines that rate a day's end balance. Zero is the fixed fourth
// line, so a balance below zero is always negative or critical. Equal lines empty the status between them.
type BalanceScale struct {
	// Comfortable is the lowest balance rated comfortable.
	Comfortable Amount
	// Low is the lowest balance rated ok. From zero up to it, a day is low.
	Low Amount
	// Critical is the lowest balance rated negative. Below it, a day is critical.
	Critical Amount
}

// The lines a new workspace starts with, in its currency's major units. The comfortable line is the one
// seen in the reference app; the other two are estimates (balance scale design §3).
const (
	DefaultComfortableBalance = 2000
	DefaultLowBalance         = 1000
	DefaultCriticalBalance    = -1000
)

// DefaultBalanceScale is the scale a new workspace starts with: the same major-unit lines in every
// currency, so 2,000.00 BRL and 2,000 JPY.
func DefaultBalanceScale(c Currency) BalanceScale {
	unit := Amount(1)
	for range c.Scale() {
		unit *= 10
	}
	return BalanceScale{
		Comfortable: DefaultComfortableBalance * unit,
		Low:         DefaultLowBalance * unit,
		Critical:    DefaultCriticalBalance * unit,
	}
}

// Validate checks the lines are in order: critical ≤ 0 ≤ low ≤ comfortable.
func (s BalanceScale) Validate() error {
	if s.Critical > 0 || s.Low < 0 || s.Comfortable < s.Low {
		return ErrBalanceScaleOutOfOrder
	}
	return nil
}

func (s BalanceScale) status(balance Amount) Status {
	switch {
	case balance >= s.Comfortable:
		return StatusComfortable
	case balance >= s.Low:
		return StatusOK
	case balance >= 0:
		return StatusLow
	case balance >= s.Critical:
		return StatusNegative
	default:
		return StatusCritical
	}
}
