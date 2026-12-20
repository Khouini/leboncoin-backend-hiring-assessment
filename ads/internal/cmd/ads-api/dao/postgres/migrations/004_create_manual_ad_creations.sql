-- One row per ad created with POST /ads, to limit how many a user creates per 24 hours.
-- It is not linked to ads: a row stays when its ad is deleted, and the bulk import adds none.
CREATE TABLE manual_ad_creations (
    user_id    UUID        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Counting the last 24 hours of a user reads only its rows of these 24 hours.
CREATE INDEX manual_ad_creations_user_id_created_at_idx ON manual_ad_creations (user_id, created_at);
