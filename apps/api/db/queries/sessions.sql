-- name: CreateSession :one
insert into sessions (user_id, token_hash, created_at, last_seen_at)
values (sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(created_at), sqlc.arg(created_at))
returning *;

-- name: GetSessionByTokenHash :one
select * from sessions
where token_hash = sqlc.arg(token_hash);

-- name: TouchSession :exec
update sessions
set last_seen_at = sqlc.arg(last_seen_at)
where id = sqlc.arg(id);

-- name: DeleteSessionByTokenHash :exec
delete from sessions
where token_hash = sqlc.arg(token_hash);

-- name: DeleteUserSessions :exec
-- Every session of the user but the one kept (a zero uuid keeps none).
delete from sessions
where user_id = sqlc.arg(user_id) and id <> sqlc.arg(keep);

-- name: DeleteExpiredUserSessions :exec
delete from sessions
where user_id = sqlc.arg(user_id)
  and (last_seen_at <= sqlc.arg(seen_before) or created_at <= sqlc.arg(created_before));
