CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,
    default_currency CHAR(3) NOT NULL DEFAULT 'RUB',
    logo_url TEXT,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    permissions JSONB NOT NULL DEFAULT '[]'::jsonb,
    UNIQUE (organization_id, code)
);

CREATE TABLE departments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(64),
    parent_id UUID REFERENCES departments (id) ON DELETE SET NULL,
    budget_amount NUMERIC(14, 2),
    budget_currency CHAR(3),
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uq_departments_org_name_lower ON departments (organization_id, lower(name));

CREATE TABLE subscription_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name VARCHAR(128) NOT NULL,
    slug VARCHAR(64) NOT NULL,
    deleted_at TIMESTAMPTZ,
    UNIQUE (organization_id, slug)
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    email CITEXT NOT NULL,
    password_hash TEXT NOT NULL,
    full_name VARCHAR(255) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    email_verified_at TIMESTAMPTZ,
    last_login_at TIMESTAMPTZ,
    department_id UUID REFERENCES departments (id) ON DELETE SET NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Europe/Moscow',
    locale VARCHAR(10) NOT NULL DEFAULT 'ru',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uq_users_org_email_active ON users (organization_id, email)
WHERE deleted_at IS NULL;

CREATE INDEX idx_users_org_email ON users (organization_id, email);
CREATE INDEX idx_users_org_department ON users (organization_id, department_id)
WHERE deleted_at IS NULL;

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by UUID REFERENCES users (id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES subscription_categories (id) ON DELETE RESTRICT,
    name VARCHAR(255) NOT NULL,
    vendor VARCHAR(128),
    status VARCHAR(32) NOT NULL,
    billing_cycle VARCHAR(16) NOT NULL,
    cost_amount NUMERIC(14, 2) NOT NULL,
    cost_currency CHAR(3) NOT NULL,
    next_payment_on DATE NOT NULL,
    renewal_reminder_days INTEGER[],
    owner_department_id UUID REFERENCES departments (id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_subscriptions_status CHECK (
        status IN ('active', 'expiring', 'inactive', 'cancelled')
    ),
    CONSTRAINT chk_subscriptions_billing CHECK (billing_cycle IN ('month', 'year'))
);

CREATE INDEX idx_subscriptions_org_status ON subscriptions (organization_id, status)
WHERE deleted_at IS NULL;
CREATE INDEX idx_subscriptions_org_next_payment ON subscriptions (organization_id, next_payment_on)
WHERE deleted_at IS NULL;
CREATE INDEX idx_subscriptions_org_dept ON subscriptions (organization_id, owner_department_id)
WHERE deleted_at IS NULL;
CREATE INDEX idx_subscriptions_org_name ON subscriptions (organization_id, lower(name))
WHERE deleted_at IS NULL;

CREATE TABLE subscription_user_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,
    seat_count INTEGER NOT NULL DEFAULT 1,
    CONSTRAINT chk_seat_positive CHECK (seat_count > 0)
);

CREATE UNIQUE INDEX uq_sub_user_assign_active ON subscription_user_assignments (subscription_id, user_id)
WHERE revoked_at IS NULL;

CREATE INDEX idx_sub_user_assign_sub ON subscription_user_assignments (subscription_id)
WHERE revoked_at IS NULL;
CREATE INDEX idx_sub_user_assign_user ON subscription_user_assignments (user_id)
WHERE revoked_at IS NULL;

CREATE TABLE subscription_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions (id) ON DELETE CASCADE,
    amount NUMERIC(14, 2) NOT NULL,
    currency CHAR(3) NOT NULL,
    paid_on DATE NOT NULL,
    invoice_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE subscription_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions (id) ON DELETE CASCADE,
    type VARCHAR(32) NOT NULL,
    file_url TEXT NOT NULL,
    title VARCHAR(255),
    uploaded_by UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind VARCHAR(32) NOT NULL,
    title TEXT NOT NULL,
    body TEXT,
    payload JSONB,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_notifications_user_unread ON notifications (user_id, created_at DESC)
WHERE read_at IS NULL;

CREATE TABLE user_notification_settings (
    user_id UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    reminder_days INTEGER[],
    email_enabled BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE audit_log (
    id BIGSERIAL PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    actor_user_id UUID REFERENCES users (id) ON DELETE SET NULL,
    action VARCHAR(64) NOT NULL,
    entity_type VARCHAR(64) NOT NULL,
    entity_id UUID,
    diff JSONB,
    ip INET,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_org_created ON audit_log (organization_id, created_at DESC);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    refresh_token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX idx_sessions_user ON sessions (user_id);
CREATE UNIQUE INDEX uq_sessions_refresh_active ON sessions (refresh_token_hash)
WHERE revoked_at IS NULL;

CREATE TABLE exchange_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    base_currency CHAR(3) NOT NULL,
    quote_currency CHAR(3) NOT NULL,
    rate NUMERIC(18, 8) NOT NULL,
    valid_on DATE NOT NULL,
    UNIQUE (base_currency, quote_currency, valid_on)
);

CREATE TABLE integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    provider VARCHAR(32) NOT NULL,
    credentials JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_enabled BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER tr_organizations_updated
BEFORE UPDATE ON organizations
FOR EACH ROW EXECUTE PROCEDURE set_updated_at();

CREATE TRIGGER tr_departments_updated
BEFORE UPDATE ON departments
FOR EACH ROW EXECUTE PROCEDURE set_updated_at();

CREATE TRIGGER tr_users_updated
BEFORE UPDATE ON users
FOR EACH ROW EXECUTE PROCEDURE set_updated_at();

CREATE TRIGGER tr_subscriptions_updated
BEFORE UPDATE ON subscriptions
FOR EACH ROW EXECUTE PROCEDURE set_updated_at();

CREATE OR REPLACE FUNCTION subscription_days_until_renewal(p_subscription_id UUID)
RETURNS INTEGER
LANGUAGE sql
STABLE
AS $$
    SELECT GREATEST(0, (s.next_payment_on - CURRENT_DATE)::INTEGER)
    FROM subscriptions s
    WHERE s.id = p_subscription_id AND s.deleted_at IS NULL;
$$;

CREATE OR REPLACE FUNCTION refresh_subscription_status(p_subscription_id UUID)
RETURNS VARCHAR(32)
LANGUAGE plpgsql
AS $$
DECLARE
    v_next DATE;
    v_status VARCHAR(32);
    v_new VARCHAR(32);
BEGIN
    SELECT next_payment_on, status INTO v_next, v_status
    FROM subscriptions
    WHERE id = p_subscription_id AND deleted_at IS NULL;

    IF NOT FOUND THEN
        RETURN NULL;
    END IF;

    IF v_status IN ('inactive', 'cancelled') THEN
        RETURN v_status;
    END IF;

    IF v_next - CURRENT_DATE <= 30 THEN
        v_new := 'expiring';
    ELSE
        v_new := 'active';
    END IF;

    UPDATE subscriptions
    SET status = v_new, updated_at = now()
    WHERE id = p_subscription_id;

    RETURN v_new;
END;
$$;

CREATE OR REPLACE VIEW v_department_subscription_spend AS
SELECT
    d.organization_id,
    d.id AS department_id,
    d.name AS department_name,
    SUM(s.cost_amount) FILTER (WHERE s.deleted_at IS NULL) AS total_amount,
    MIN(s.cost_currency) AS currency_note
FROM departments d
LEFT JOIN subscriptions s ON s.owner_department_id = d.id AND s.deleted_at IS NULL
WHERE d.deleted_at IS NULL
GROUP BY d.organization_id, d.id, d.name;
