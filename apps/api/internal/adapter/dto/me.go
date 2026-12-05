package dto

import "github.com/CastilhoBorges/horizon-money/apps/api/internal/app"

// MeBody is the caller's profile and settings. It never carries a credential (golden rule 13).
type MeBody struct {
	ID                   string `json:"id" format:"uuid"`
	Email                string `json:"email"`
	DisplayName          string `json:"display_name"`
	Timezone             string `json:"timezone" example:"America/Sao_Paulo" doc:"IANA name; defines today."`
	MainCurrency         string `json:"main_currency" example:"BRL" doc:"Currency of the consolidated view."`
	SavingsRateTargetMin string `json:"savings_rate_target_min" example:"20.00" doc:"Lower bound of the ideal savings rate, in percent."`
	SavingsRateTargetMax string `json:"savings_rate_target_max" example:"30.00" doc:"Upper bound of the ideal savings rate, in percent."`
	Today                string `json:"today" format:"date" doc:"Today's date in the caller's timezone: the forecast counts on the days after it."`
}

// Me maps the caller's profile.
func Me(p app.Profile) MeBody {
	u := p.User
	return MeBody{
		ID:                   u.ID.String(),
		Email:                u.Email,
		DisplayName:          u.DisplayName,
		Timezone:             u.Timezone,
		MainCurrency:         u.MainCurrency.Code(),
		SavingsRateTargetMin: u.SavingsTarget.Min.Format(),
		SavingsRateTargetMax: u.SavingsTarget.Max.Format(),
		Today:                p.Today.String(),
	}
}

// UpdateMeInputBody is a change to the caller's settings; a field left out keeps its value.
type UpdateMeInputBody struct {
	DisplayName          *string `json:"display_name,omitempty"`
	Timezone             *string `json:"timezone,omitempty" example:"America/Sao_Paulo"`
	MainCurrency         *string `json:"main_currency,omitempty" example:"BRL"`
	SavingsRateTargetMin *string `json:"savings_rate_target_min,omitempty" example:"20" doc:"Percent, up to two decimals."`
	SavingsRateTargetMax *string `json:"savings_rate_target_max,omitempty" example:"30" doc:"Percent, up to two decimals."`
}

// Change is the use case's input.
func (b UpdateMeInputBody) Change() app.SettingsChange {
	return app.SettingsChange{
		DisplayName:      b.DisplayName,
		Timezone:         b.Timezone,
		MainCurrency:     b.MainCurrency,
		SavingsTargetMin: b.SavingsRateTargetMin,
		SavingsTargetMax: b.SavingsRateTargetMax,
	}
}
