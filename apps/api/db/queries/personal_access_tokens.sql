-- name: CreatePersonalAccessToken :one
insert into personal_access_tokens (user_id, name, token_hash, created_at)
values (sqlc.arg(user_id), sqlc.arg(name), sqlc.arg(token_hash), sqlc.arg(created_at))
returning *;

-- name: GetPersonalAccessTokenByHash :one
select * from personal_access_tokens
where token_hash = sqlc.arg(token_hash);

-- name: TouchPersonalAccessToken :exec
update personal_access_tokens
set last_used_at = sqlc.arg(last_used_at)
where id = sqlc.arg(id);

-- name: ListPersonalAccessTokens :many
select * from personal_access_tokens
where user_id = sqlc.arg(user_id)
order by created_at, id;

-- name: DeletePersonalAccessToken :execrows
delete from personal_access_tokens
where user_id = sqlc.arg(user_id) and id = sqlc.arg(id);
