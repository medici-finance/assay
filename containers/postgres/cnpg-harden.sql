-- Run ONCE on a new CloudNativePG cluster, after it is healthy, in the current primary over its
-- local socket (docs/postgres.md §"Harden a new cluster"). The Kubernetes counterpart of
-- initdb/00-harden.sql. Idempotent.
--
-- It is not a `postInitSQL` entry because it also grants to two roles the operator creates only
-- after initdb has finished.
--
-- A cell role connects to its own database only: PUBLIC loses CONNECT and TEMPORARY on the
-- maintenance database, on template1 and on `app`, the database initdb creates by default.
REVOKE CONNECT, TEMPORARY ON DATABASE postgres FROM PUBLIC;
REVOKE CONNECT, TEMPORARY ON DATABASE template1 FROM PUBLIC;
REVOKE CONNECT, TEMPORARY ON DATABASE app FROM PUBLIC;

-- The operator's own roles keep what they used PUBLIC for: pg_rewind connects to `postgres` as
-- streaming_replica, and the metrics exporter queries `postgres` and `app`.
GRANT CONNECT ON DATABASE postgres TO streaming_replica;
GRANT CONNECT ON DATABASE postgres TO cnpg_metrics_exporter;
GRANT CONNECT ON DATABASE app TO cnpg_metrics_exporter;
