package mcpapi

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// instructions are sent at initialization (MCP server design §9.1). The tool descriptions repeat the
// rule that concerns them, and the error hints back them.
const instructions = `Horizon Money forecasts a balance day by day for the coming months, per workspace. Each workspace has one balance and one currency.

Formats:
- Amounts are decimal text in the workspace's currency, such as 45.90.
- Dates are YYYY-MM-DD and months YYYY-MM, in the user's timezone. horizon_get_settings gives today's date: use it, not your own clock.

The user may speak Portuguese (pt-BR): entrada = income, saída = expense, diário = daily, economia = saving, cartão = card, previsão = forecast, dia conferido = checked day, parcela = part.

Ask, don't guess. Ask the user:
- which workspace, when they have more than one and named none;
- this, following or all, on every edit or delete of an occurrence of a series;
- the movement type, when nothing in the request points to one: suggest one and confirm it;
- the date, when it could fall in this month or the next;
- before deleting a workspace, a movement or a transfer.

Ids: never invent one. List the records and pick the id from the result.

Answer in the user's language.`

// prompt is one of the scripts of §9.2: its arguments and the text it renders from them.
type prompt struct {
	name, title, description string
	arguments                []*mcp.PromptArgument
	render                   func(args map[string]string) string
}

func addPrompts(s *mcp.Server, d door) {
	for _, p := range prompts {
		s.AddPrompt(&mcp.Prompt{Name: p.name, Title: p.title, Description: p.description, Arguments: p.arguments},
			func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				d.log.InfoContext(ctx, "mcp.prompt.served", "prompt", p.name)
				return &mcp.GetPromptResult{
					Description: p.description,
					Messages: []*mcp.PromptMessage{{
						Role: "user", Content: &mcp.TextContent{Text: p.render(req.Params.Arguments)},
					}},
				}, nil
			})
	}
}

var workspaceArgument = &mcp.PromptArgument{
	Name: "workspace", Title: "Workspace", Description: "The workspace's name or id; asked for when the user has several.",
}

var prompts = []prompt{
	{
		name: "close_month", title: "Close my month",
		description: "Review a month's summary, then decide with the user what to review or mark as checked.",
		arguments: []*mcp.PromptArgument{
			{Name: "month", Title: "Month", Description: "The month, YYYY-MM; the current month when left out."},
			workspaceArgument,
		},
		render: func(args map[string]string) string {
			return script(
				"Help the user close "+given(args, "month", "the current month (today's date comes from horizon_get_settings)")+
					" in the workspace "+given(args, "workspace", "they name")+".",
				"If no workspace was named and horizon_list_workspaces returns more than one, ask which one.",
				"Read horizon_get_month_summary and show the performance with its label, the savings rate against the target band, the cost of living, and the average daily spending against the daily forecast.",
				"Then ask what the user wants next: review the past days with no daily spending logged (horizon_get_month_table with type daily), mark days as checked (horizon_check_day), or stop at the summary.",
				"Log or check only what the user confirms.",
			)
		},
	},
	{
		name: "can_i_afford", title: "Can I afford it?",
		description: "Tell whether spending an amount on a date keeps the balance out of trouble. Logs nothing.",
		arguments: []*mcp.PromptArgument{
			{Name: "amount", Title: "Amount", Description: "The amount to spend, decimal text in the workspace's currency.", Required: true},
			{Name: "date", Title: "Date", Description: "The day of the spending, YYYY-MM-DD; today when left out."},
			workspaceArgument,
		},
		render: func(args map[string]string) string {
			return script(
				"The user asks whether they can afford spending "+given(args, "amount", "an amount they name")+
					" on "+given(args, "date", "today (horizon_get_settings gives today's date)")+
					" in the workspace "+given(args, "workspace", "they name")+".",
				"If no workspace was named and horizon_list_workspaces returns more than one, ask which one.",
				"Read the workspace's balance scale with horizon_get_workspace, and the balance table with horizon_get_horizon from the month of that date.",
				"Report the lowest end balance from that date on, and the first day that would turn low, negative or critical if the amount were spent on that date: every end balance from that date on drops by the amount.",
				"Log nothing.",
			)
		},
	},
	{
		name: "log_spending", title: "Log today's spending",
		description: "Ask for today's spending, log each item and show today's end balance.",
		arguments:   []*mcp.PromptArgument{workspaceArgument},
		render: func(args map[string]string) string {
			return script(
				"Help the user log today's spending in the workspace "+given(args, "workspace", "they name")+".",
				"If no workspace was named and horizon_list_workspaces returns more than one, ask which one.",
				"Ask what they spent today. Suggest their existing tags (horizon_list_tags).",
				"Confirm the type when it is unclear: daily (diário) for day-to-day spending, expense (saída) for bills, card (cartão) for card purchases.",
				"Create each movement with horizon_create_movement, dated today (horizon_get_settings gives today's date).",
				"Then show today's end balance with horizon_get_day.",
			)
		},
	},
}

// given is an argument's value, or what the agent should use when it was left out.
func given(args map[string]string, name, otherwise string) string {
	if v := strings.TrimSpace(args[name]); v != "" {
		return v
	}
	return otherwise
}

// script joins a prompt's steps, with the rules every prompt shares.
func script(steps ...string) string {
	return strings.Join(steps, "\n") +
		"\nFollow the server's instructions: ask, don't guess, and never invent an id.\nAnswer in the user's language."
}
