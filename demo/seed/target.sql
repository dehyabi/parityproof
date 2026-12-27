-- Target database for the parityproof demo.
-- Deliberately imperfect: a missing table, a missing index, a changed column
-- type, a changed default, extra and missing rows, and a missing sequence.

CREATE TABLE customers (
    id         bigserial PRIMARY KEY,
    email      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id          bigserial PRIMARY KEY,
    customer_id bigint        NOT NULL REFERENCES customers (id),
    total       numeric(12,2) NOT NULL,
    status      varchar(32)   NOT NULL DEFAULT 'pending',
    created_at  timestamptz   NOT NULL
);

INSERT INTO customers (email) VALUES
    ('a@example.com'),
    ('b@example.com'),
    ('c@example.com'),
    ('d@example.com');

INSERT INTO orders (customer_id, total, status, created_at) VALUES
    (1, 150000, 'paid',    now()),
    (2, 89000,  'pending', now());
