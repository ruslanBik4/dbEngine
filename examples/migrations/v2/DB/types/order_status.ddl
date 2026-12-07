-- v2: a new enum value is added with ALTER TYPE ... ADD VALUE
CREATE TYPE order_status AS ENUM ('new', 'paid', 'shipped');
