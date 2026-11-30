-- Transfers are read and deleted by user (cascade on user delete, ownership checks); the table had no
-- index on user_id.

-- +goose Up
create index transfers_user_id_idx on transfers (user_id);

-- +goose Down
drop index transfers_user_id_idx;
