CREATE TABLE IF NOT EXISTS res_users (
    id            SERIAL PRIMARY KEY,
    login         VARCHAR(64) NOT NULL UNIQUE,
    name          VARCHAR(255),
    password_hash VARCHAR(255) NOT NULL,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    create_uid    INTEGER,
    create_date   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    write_uid     INTEGER,
    write_date    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_res_users_login ON res_users(login);
