-- +goose Up
CREATE TABLE campaigns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    push BOOLEAN NOT NULL,
    email BOOLEAN NOT NULL,
    texts JSONB NOT NULL CHECK (texts ? 'pl'),
    image_media_id UUID REFERENCES media(id) ON DELETE SET NULL,
    link TEXT CHECK (link LIKE 'https://%'),
    university_ids TEXT[] NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'scheduled', 'sent')),
    send_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (push OR email),
    CHECK ((status = 'draft') = (send_at IS NULL))
);

CREATE INDEX idx_campaigns_created_at_id ON campaigns (created_at DESC, id DESC);
CREATE INDEX idx_campaigns_image_media_id ON campaigns (image_media_id);
CREATE INDEX idx_campaigns_due ON campaigns (send_at) WHERE status = 'scheduled';

CREATE TRIGGER set_campaigns_updated_at
BEFORE UPDATE ON campaigns
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE campaign_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel TEXT NOT NULL CHECK (channel IN ('push', 'email')),
    sent_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    opened_at TIMESTAMPTZ,
    clicked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_campaign_deliveries_campaign_user_channel ON campaign_deliveries (campaign_id, user_id, channel);
CREATE INDEX idx_campaign_deliveries_user_id ON campaign_deliveries (user_id);

CREATE TABLE onboarding_nudges (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE onboarding_nudges;
DROP TABLE campaign_deliveries;
DROP TABLE campaigns;
