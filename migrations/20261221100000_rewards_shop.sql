-- +goose Up
-- What each action pays and each paid action costs, set in the admin panel. 0 pays nothing.
CREATE TABLE coin_rates (
    key TEXT PRIMARY KEY CHECK (key IN (
        'welcome', 'like_given', 'like_received', 'comment', 'profile_complete', 'birth_date', 'referral',
        'referral_joined', 'daily_quests', 'faq_approved', 'name_color', 'post_frame',
        'chat_color', 'super_like'
    )),
    amount INT NOT NULL CHECK (amount BETWEEN 0 AND 10000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER set_coin_rates_updated_at
BEFORE UPDATE ON coin_rates
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

INSERT INTO coin_rates (key, amount) VALUES
    ('welcome', 100), ('like_given', 1), ('like_received', 1), ('comment', 1), ('profile_complete', 50),
    ('birth_date', 10), ('referral', 100), ('referral_joined', 50), ('daily_quests', 10), ('faq_approved', 5),
    ('name_color', 100), ('post_frame', 50), ('chat_color', 200), ('super_like', 50);

-- An action whose reward is 0 still leaves its row, so it counts once and is not paid after the reward returns.
ALTER TABLE coin_grants DROP CONSTRAINT coin_grants_amount_check;
ALTER TABLE coin_grants ADD CONSTRAINT coin_grants_amount_check CHECK (amount >= 0);

CREATE TABLE coin_spends (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason TEXT NOT NULL CHECK (reason IN ('name_color', 'post_frame', 'chat_color', 'super_like', 'item', 'gift')),
    ref_id UUID,
    amount INT NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_coin_spends_user_created ON coin_spends (user_id, created_at DESC, id DESC);

CREATE TABLE shop_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind TEXT NOT NULL CHECK (kind IN ('badge', 'frame', 'perk')),
    value TEXT NOT NULL CHECK (value <> ''),
    price INT NOT NULL CHECK (price BETWEEN 0 AND 10000),
    on_sale BOOLEAN NOT NULL,
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at)
);

CREATE UNIQUE INDEX uq_shop_items_kind_value ON shop_items (kind, value);
CREATE INDEX idx_shop_items_created_at_id ON shop_items (created_at DESC, id DESC);

CREATE TRIGGER set_shop_items_updated_at
BEFORE UPDATE ON shop_items
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

-- The right to a moving avatar is sold like any other item, so its price is set the same way.
INSERT INTO shop_items (kind, value, price, on_sale) VALUES ('perk', 'gif_avatar', 1000, TRUE);

CREATE TABLE owned_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_id UUID NOT NULL REFERENCES shop_items(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_owned_items_user_item ON owned_items (user_id, item_id);
CREATE INDEX idx_owned_items_item_id ON owned_items (item_id);

CREATE TABLE worn_styles (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    name_hue INT CHECK (name_hue BETWEEN 0 AND 359),
    badge TEXT,
    frame TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER set_worn_styles_updated_at
BEFORE UPDATE ON worn_styles
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

-- +goose Down
DROP TABLE worn_styles;
DROP TABLE owned_items;
DROP TABLE shop_items;

UPDATE coin_balances b
SET coins = b.coins + s.spent
FROM (SELECT user_id, SUM(amount)::int AS spent FROM coin_spends GROUP BY user_id) s
WHERE b.user_id = s.user_id;
DROP TABLE coin_spends;

DELETE FROM coin_grants WHERE amount = 0;
ALTER TABLE coin_grants DROP CONSTRAINT coin_grants_amount_check;
ALTER TABLE coin_grants ADD CONSTRAINT coin_grants_amount_check CHECK (amount > 0);

DROP TABLE coin_rates;
