-- One row per import sent with an Idempotency-Key.
-- The primary key is what stops the same key from importing twice, even for two requests at the same time.
CREATE TABLE ad_imports (
    user_id         UUID        NOT NULL,
    idempotency_key UUID        NOT NULL,
    content_hash    TEXT        NOT NULL,
    ad_ids          BIGINT[]    NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);
