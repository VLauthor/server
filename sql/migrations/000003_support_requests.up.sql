CREATE TABLE password_support_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id UUID REFERENCES users (id) ON DELETE SET NULL,
    requested_email CITEXT NOT NULL,
    message TEXT,
    status VARCHAR(16) NOT NULL DEFAULT 'new',
    processed_by UUID REFERENCES users (id) ON DELETE SET NULL,
    processed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_password_support_requests_status CHECK (status IN ('new', 'completed', 'rejected'))
);

CREATE INDEX idx_password_support_requests_org_status
ON password_support_requests (organization_id, status, created_at DESC);
