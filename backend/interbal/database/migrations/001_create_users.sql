CREATE EXTENSION IF NOT EXISTS pgcrypto;


CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email VARCHAR UNIQUE NOT NULL,
  name VARCHAR,
  avatar_url VARCHAR,
  role VARCHAR NOT NULL DEFAULT 'user' CHECK (role IN ('user','admin')),
  create_at TIMESTAMP NOT NULL DEFAULT NOW()
);
