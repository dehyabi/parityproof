-- Source database for the parityproof demo.
-- Seeded into the "source-db" container (port 55432).

CREATE TABLE customers (
    id         bigserial PRIMARY KEY,
    email      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id          bigserial PRIMARY KEY,
    customer_id bigint        NOT NULL REFERENCES customers (id),
    total       numeric(12,2) NOT NULL,
    status      text          NOT NULL DEFAULT 'pending',
    created_at  timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX orders_customer_id_idx ON orders (customer_id);

CREATE TABLE products (
    id   bigserial PRIMARY KEY,
    sku  text NOT NULL UNIQUE,
    name text NOT NULL
);

INSERT INTO customers (email) VALUES
    ('a@example.com'),
    ('b@example.com'),
    ('c@example.com');

INSERT INTO orders (customer_id, total, status) VALUES
    (1, 150000, 'paid'),
    (2, 89000,  'pending'),
    (3, 42000,  'paid');

INSERT INTO products (sku, name) VALUES
    ('SKU-1', 'Kopi'),
    ('SKU-2', 'Teh');
