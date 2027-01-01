-- +goose Up
CREATE TABLE IF NOT EXISTS users (
   id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
   email VARCHAR(255) NOT NULL UNIQUE CONSTRAINT users_email_lowercase CHECK (email = lower(email)),
   username VARCHAR(255) NOT NULL UNIQUE,
   password TEXT NOT NULL,
   age SMALLINT NOT NULL,
   description VARCHAR(1000) NOT NULL,
   created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
   updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE users;
