-- The balance scale (balance scale design): three lines per workspace rate each day's end balance.
-- The use case writes a new workspace's lines from its currency, so they have no column default.
-- Rows written before this migration (development databases only, nothing was released) keep their old
-- three levels: the comfortable line takes the old low line, and the critical line sits at zero.

-- +goose Up
alter table workspaces
    add column comfortable_balance_threshold bigint,
    add column critical_balance_threshold bigint;

update workspaces
set low_balance_threshold = greatest(low_balance_threshold, 0),
    comfortable_balance_threshold = greatest(low_balance_threshold, 0),
    critical_balance_threshold = 0;

alter table workspaces
    alter column comfortable_balance_threshold set not null,
    alter column critical_balance_threshold set not null,
    alter column low_balance_threshold drop default,
    add constraint workspaces_balance_scale_check check (
        critical_balance_threshold <= 0
        and low_balance_threshold >= 0
        and comfortable_balance_threshold >= low_balance_threshold
    );

-- +goose Down
alter table workspaces
    drop constraint workspaces_balance_scale_check,
    alter column low_balance_threshold set default 0,
    drop column critical_balance_threshold,
    drop column comfortable_balance_threshold;
