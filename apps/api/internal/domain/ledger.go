package domain

import "slices"

// The horizon's length in months (§4.9): the current month and the next two by default.
const (
	DefaultHorizonMonths = 3
	MaxHorizonMonths     = 12
)

// Entry is one movement that counts on a date: a one-off movement or an expanded occurrence of a series.
type Entry struct {
	Date   Date
	Type   MovementType
	Amount Amount // > 0; the type gives the sign
}

// TransferLeg is one workspace's side of a transfer, in that workspace's currency.
type TransferLeg struct {
	Date     Date
	Amount   Amount // > 0
	Incoming bool   // true when the money arrives in this workspace
}

// Totals are the amounts of each movement type.
type Totals struct {
	Income, Expense, Daily, Saving, Card Amount
}

func (t *Totals) add(kind MovementType, a Amount) {
	switch kind {
	case TypeIncome:
		t.Income += a
	case TypeExpense:
		t.Expense += a
	case TypeDaily:
		t.Daily += a
	case TypeSaving:
		t.Saving += a
	case TypeCard:
		t.Card += a
	}
}

func (t *Totals) sum(o Totals) {
	t.Income += o.Income
	t.Expense += o.Expense
	t.Daily += o.Daily
	t.Saving += o.Saving
	t.Card += o.Card
}

// Only keeps the total of one movement type and zeroes the rest. An empty type keeps every total.
func (t Totals) Only(kind MovementType) Totals {
	if kind == "" {
		return t
	}
	var out Totals
	out.add(kind, t.of(kind))
	return out
}

func (t Totals) of(kind MovementType) Amount {
	switch kind {
	case TypeIncome:
		return t.Income
	case TypeExpense:
		return t.Expense
	case TypeDaily:
		return t.Daily
	case TypeSaving:
		return t.Saving
	case TypeCard:
		return t.Card
	}
	return 0
}

// net is what the movements do to the balance: income in, everything else out.
func (t Totals) net() Amount { return t.Income - t.Expense - t.Daily - t.Saving - t.Card }

// Day is one row of the balance table.
type Day struct {
	Date         Date
	Totals       Totals
	TransfersIn  Amount
	TransfersOut Amount
	Forecast     Amount
	End          Amount
	IsWeekend    bool
	Status       Status
}

// Ledger is one workspace as the domain reads it: its settings plus every entry and transfer leg that
// counts. Use cases build it from one-off movements, expanded series and transfers.
type Ledger struct {
	// Start is D0, the first day the workspace tracks.
	Start Date
	// InitialBalance is the balance at the start of D0.
	InitialBalance Amount
	// DailyForecast is the daily value (DailyValue) applied to days after today.
	DailyForecast Amount
	// Scale rates each day's end balance.
	Scale     BalanceScale
	Entries   []Entry
	Transfers []TransferLeg
}

// flows are what moves the balance on one date.
type flows struct {
	totals  Totals
	in, out Amount
}

// Days is the balance table between the from and to dates, inclusive (§4.9). It never starts before D0, and entries and
// legs dated before D0 are ignored. The forecast applies to days after today, from D0 on.
func (l Ledger) Days(from, to, today Date) []Day {
	from = later(from, l.Start)
	if to.Before(from) {
		return nil
	}
	byDate := l.flowsBetween(l.Start, to)

	out := make([]Day, 0, to.DaysSince(from)+1)
	balance := l.InitialBalance
	for d := l.Start; !d.After(to); d = d.AddDays(1) {
		f := byDate[d]
		forecast := l.forecastOn(d, today)
		balance += f.totals.net() + f.in - f.out - forecast
		if d.Before(from) {
			continue
		}
		out = append(out, Day{
			Date: d, Totals: f.totals, TransfersIn: f.in, TransfersOut: f.out, Forecast: forecast,
			End: balance, IsWeekend: d.IsWeekend(), Status: l.Scale.status(balance),
		})
	}
	return out
}

// Horizon is the balance table over the given number of months, starting with first (§4.9).
func (l Ledger) Horizon(first Month, months int, today Date) ([]Day, error) {
	if months < 1 || months > MaxHorizonMonths {
		return nil, ErrHorizonOutOfRange
	}
	return l.Days(first.First(), first.Add(months-1).Last(), today), nil
}

// flowsBetween groups by date the entries and legs dated between from and to, inclusive. It is the one
// place that drops what is dated before D0, so the balance table and the summaries count the same money.
func (l Ledger) flowsBetween(from, to Date) map[Date]flows {
	from = later(from, l.Start)
	byDate := make(map[Date]flows)
	for _, e := range l.Entries {
		if inRange(e.Date, from, to) {
			f := byDate[e.Date]
			f.totals.add(e.Type, e.Amount)
			byDate[e.Date] = f
		}
	}
	for _, leg := range l.Transfers {
		if inRange(leg.Date, from, to) {
			f := byDate[leg.Date]
			if leg.Incoming {
				f.in += leg.Amount
			} else {
				f.out += leg.Amount
			}
			byDate[leg.Date] = f
		}
	}
	return byDate
}

// forecastOn is the forecast that counts on d: the daily value after today and from D0 on, else zero.
// At the user's midnight the day becomes today and its forecast disappears.
func (l Ledger) forecastOn(d, today Date) Amount {
	if l.hasForecast(d, today) {
		return l.DailyForecast
	}
	return 0
}

// hasForecast reports whether d carries the forecast: it is after today and on or after D0.
func (l Ledger) hasForecast(d, today Date) bool { return d.After(today) && !d.Before(l.Start) }

// NewLedger builds a workspace's ledger up to the date to from its stored records: the daily value of its
// forecast categories, its one-offs dated from D0 through to, each series expanded over that range with
// its occurrence edits, and its side of each transfer. Records of other workspaces are ignored, and a
// corrupt series is an error, never a wrong balance.
func NewLedger(w Workspace, categories []ForecastCategory, movements []Movement, edits map[ID][]OccurrenceEdit, transfers []Transfer, to Date) (Ledger, error) {
	monthly := make([]Amount, 0, len(categories))
	for _, c := range categories {
		monthly = append(monthly, c.MonthlyAmount)
	}
	daily, err := DailyValue(monthly, w.ForecastDivisor)
	if err != nil {
		return Ledger{}, err
	}
	l := Ledger{Start: w.Start, InitialBalance: w.InitialBalance, DailyForecast: daily, Scale: w.Scale}

	own := slices.DeleteFunc(slices.Clone(movements), func(m Movement) bool { return m.WorkspaceID != w.ID })
	lines, err := MovementLines(own, edits, w.Start, to)
	if err != nil {
		return Ledger{}, err
	}
	for _, line := range lines {
		l.Entries = append(l.Entries, Entry{Date: line.Date, Type: line.Type, Amount: line.Amount})
	}

	for _, t := range transfers {
		if !inRange(t.Date, w.Start, to) {
			continue
		}
		if leg, _, ok := t.Leg(w.ID); ok {
			l.Transfers = append(l.Transfers, leg)
		}
	}
	return l, nil
}

func exceptionsOf(edits []OccurrenceEdit) map[Date]Exception {
	if len(edits) == 0 {
		return nil
	}
	out := make(map[Date]Exception, len(edits))
	for _, e := range edits {
		out[e.Original] = e.Exception
	}
	return out
}

// Leg is the side of the transfer that the workspace sees, in its currency, with the id of the workspace on
// the other side. It is false when the workspace is not part of the transfer.
func (t Transfer) Leg(workspaceID ID) (leg TransferLeg, other ID, ok bool) {
	switch workspaceID {
	case t.FromWorkspaceID:
		return TransferLeg{Date: t.Date, Amount: t.AmountSent}, t.ToWorkspaceID, true
	case t.ToWorkspaceID:
		return TransferLeg{Date: t.Date, Amount: t.AmountReceived, Incoming: true}, t.FromWorkspaceID, true
	}
	return TransferLeg{}, ID{}, false
}
