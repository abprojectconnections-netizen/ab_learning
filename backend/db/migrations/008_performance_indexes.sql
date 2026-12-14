-- 008: indexes found by the local load test (perf/README.md).
--
-- Additive only: adds indexes, changes no data. Each one backs a query that
-- otherwise scanned or sorted a whole table under load.

-- Payment webhooks and sandbox pay look a payment up by provider_ref with
-- SELECT ... FOR UPDATE. Without an index InnoDB scanned and locked every
-- payment row, so concurrent payments and refunds waited on each other.
CREATE INDEX idx_payments_provider_ref ON payments (provider_ref);

-- Admin dashboard revenue and "sales today" sum successful payments.
CREATE INDEX idx_payments_status_paid ON payments (status, paid_at, amount);

-- Admin dashboard GMV sums paid/refunded orders.
CREATE INDEX idx_orders_status_total ON orders (status, grand_total);

-- Catalog list and search sort published courses by popularity; home
-- recommendations by rating. These let MySQL read in order and stop at LIMIT.
CREATE INDEX idx_courses_status_popular ON courses (status, student_count, id);
CREATE INDEX idx_courses_category_popular ON courses (category_id, status, student_count, id);
CREATE INDEX idx_courses_status_rating ON courses (status, rating_avg, student_count);
