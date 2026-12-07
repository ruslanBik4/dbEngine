-- One file per table: the file name is the table name.
-- On every start dbEngine compares this definition with the live table
-- and adds or alters columns, indexes and comments that differ.
CREATE TABLE users
(
    id         SERIAL              NOT NULL,
    name       character varying   NOT NULL,
    email      character varying   NOT NULL,
    age        integer,
    tags       character varying[] NOT NULL DEFAULT '{}',
    created_at timestamptz         NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
);

COMMENT ON TABLE users IS 'Registered users';
COMMENT ON COLUMN users.email IS 'Login e-mail, unique';

CREATE UNIQUE INDEX IF NOT EXISTS users_email_idx ON users (email);
