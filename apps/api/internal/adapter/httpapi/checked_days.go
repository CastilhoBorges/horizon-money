package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

type checkedDayInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Date string `path:"date" doc:"The day, YYYY-MM-DD."`
}

func registerCheckedDays(api huma.API, uc *app.CheckedDays) {
	for _, op := range []struct {
		method, id, summary string
		run                 func(context.Context, domain.ID, domain.ID, domain.Date) error
	}{
		{http.MethodPut, "check-day", "Mark a day as checked", uc.Set},
		{http.MethodDelete, "uncheck-day", "Clear a day's checked mark", uc.Unset},
	} {
		o := operation(op.method, "/workspaces/{id}/days/{date}/check", op.id, op.summary, workspacesTag)
		o.DefaultStatus = http.StatusNoContent
		huma.Register(api, o, func(ctx context.Context, in *checkedDayInput) (*struct{}, error) {
			day, err := domain.ParseDate(in.Date)
			if err != nil {
				return nil, problemFrom(err)
			}
			return withID(in.ID, func(id domain.ID) (*struct{}, error) { return nil, op.run(ctx, caller(ctx), id, day) })
		})
	}
}
