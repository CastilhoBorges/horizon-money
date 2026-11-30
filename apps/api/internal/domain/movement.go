package domain

// MovementType is what a movement is. The type gives the sign: income adds to the balance and every
// other type subtracts from it.
type MovementType string

// The five movement types (§4.5).
const (
	TypeIncome  MovementType = "income"
	TypeExpense MovementType = "expense"
	TypeDaily   MovementType = "daily"
	TypeSaving  MovementType = "saving"
	TypeCard    MovementType = "card"
)

// ValidateFilter accepts the empty type, which filters nothing, or one of the five movement types.
func (t MovementType) ValidateFilter() error {
	if t != "" && !t.isValid() {
		return ErrUnknownMovementType
	}
	return nil
}

func (t MovementType) isValid() bool {
	switch t {
	case TypeIncome, TypeExpense, TypeDaily, TypeSaving, TypeCard:
		return true
	}
	return false
}
