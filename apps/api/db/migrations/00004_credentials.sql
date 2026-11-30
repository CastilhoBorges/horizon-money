-- Account credentials (accounts API design §5): a password hash on users, sessions and personal access
-- tokens. Only hashes are stored. Session and token times come from the application's clock, so their
-- expiry can be tested; they have no default.

-- +goose Up
alter table users
    add column password_hash text
        constraint users_password_hash_argon2id check (password_hash like '$argon2id$%');

create table sessions (
    id uuid primary key default uuidv7(),
    user_id uuid not null references users (id) on delete cascade,
    token_hash bytea not null,
    created_at timestamptz not null,
    last_seen_at timestamptz not null,
    constraint sessions_token_hash_key unique (token_hash),
    constraint sessions_token_hash_length check (octet_length(token_hash) = 32)
);
create index sessions_user_id_idx on sessions (user_id);

create table personal_access_tokens (
    id uuid primary key default uuidv7(),
    user_id uuid not null references users (id) on delete cascade,
    name text not null,
    token_hash bytea not null,
    created_at timestamptz not null,
    last_used_at timestamptz,
    constraint personal_access_tokens_name_length check (char_length(name) between 1 and 50),
    constraint personal_access_tokens_token_hash_key unique (token_hash),
    constraint personal_access_tokens_token_hash_length check (octet_length(token_hash) = 32)
);
create index personal_access_tokens_user_id_idx on personal_access_tokens (user_id);

-- +goose Down
drop table personal_access_tokens;
drop table sessions;
alter table users drop column password_hash;
