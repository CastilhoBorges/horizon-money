-- name: CreateUser :one
insert into users (email, display_name, password_hash)
values (sqlc.arg(email), sqlc.arg(display_name), sqlc.narg(password_hash))
returning *;

-- name: GetUser :one
select * from users
where id = sqlc.arg(id);

-- name: GetUserByEmail :one
select * from users
where lower(email) = lower(sqlc.arg(email));

-- name: SetUserPasswordHash :execrows
update users
set password_hash = sqlc.arg(password_hash), updated_at = now()
where id = sqlc.arg(id);

-- name: UpdateUserSettings :execrows
update users
set display_name = sqlc.arg(display_name),
    timezone = sqlc.arg(timezone),
    main_currency = sqlc.arg(main_currency),
    savings_rate_target_min = sqlc.arg(savings_rate_target_min),
    savings_rate_target_max = sqlc.arg(savings_rate_target_max),
    updated_at = now()
where id = sqlc.arg(id);
