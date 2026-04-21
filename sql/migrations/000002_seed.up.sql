INSERT INTO organizations (id, name, slug, default_currency)
VALUES (
    '11111111-1111-1111-1111-111111111111',
    'ООО Пример',
    'acme',
    'RUB'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO departments (id, organization_id, name, code)
VALUES (
    '22222222-2222-2222-2222-222222222201',
    '11111111-1111-1111-1111-111111111111',
    'Продукт',
    'product'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_categories (id, organization_id, name, slug)
VALUES (
    '33333333-3333-3333-3333-333333333301',
    '11111111-1111-1111-1111-111111111111',
    'Продуктивность',
    'productivity'
)
ON CONFLICT (organization_id, slug) DO NOTHING;

INSERT INTO roles (id, organization_id, code, name, permissions)
VALUES
    (
        '44444444-4444-4444-4444-444444444401',
        '11111111-1111-1111-1111-111111111111',
        'superadmin',
        'Суперадмин',
        '[]'::jsonb
    ),
    (
        '44444444-4444-4444-4444-444444444402',
        '11111111-1111-1111-1111-111111111111',
        'admin',
        'Администратор',
        '[]'::jsonb
    ),
    (
        '44444444-4444-4444-4444-444444444403',
        '11111111-1111-1111-1111-111111111111',
        'manager',
        'Менеджер',
        '[]'::jsonb
    ),
    (
        '44444444-4444-4444-4444-444444444404',
        '11111111-1111-1111-1111-111111111111',
        'employee',
        'Сотрудник',
        '[]'::jsonb
    )
ON CONFLICT (organization_id, code) DO NOTHING;

INSERT INTO users (
    id,
    organization_id,
    email,
    password_hash,
    full_name,
    department_id,
    is_active
)
VALUES (
    '55555555-5555-5555-5555-555555555501',
    '11111111-1111-1111-1111-111111111111',
    'admin@corp.local',
    '$2a$10$Fm.IaHJI1kBgm0IFM.qD0OKwXlaHefh8nkJSE2R4yr56dKzkF6bUW',
    'Анна Смирнова',
    '22222222-2222-2222-2222-222222222201',
    true
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
VALUES ('55555555-5555-5555-5555-555555555501', '44444444-4444-4444-4444-444444444402')
ON CONFLICT (user_id, role_id) DO NOTHING;

INSERT INTO exchange_rates (base_currency, quote_currency, rate, valid_on)
VALUES ('USD', 'RUB', 92.50000000, CURRENT_DATE)
ON CONFLICT (base_currency, quote_currency, valid_on) DO NOTHING;

INSERT INTO subscriptions (
    id,
    organization_id,
    category_id,
    name,
    vendor,
    status,
    billing_cycle,
    cost_amount,
    cost_currency,
    next_payment_on,
    owner_department_id,
    metadata
)
VALUES (
    '66666666-6666-6666-6666-666666666601',
    '11111111-1111-1111-1111-111111111111',
    '33333333-3333-3333-3333-333333333301',
    'Notion Enterprise',
    'Notion',
    'active',
    'month',
    110400.00,
    'RUB',
    CURRENT_DATE + 30,
    '22222222-2222-2222-2222-222222222201',
    '{}'::jsonb
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_payments (id, subscription_id, amount, currency, paid_on)
VALUES (
    '77777777-7777-7777-7777-777777777701',
    '66666666-6666-6666-6666-666666666601',
    110400.00,
    'RUB',
    CURRENT_DATE - 20
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_documents (id, subscription_id, type, file_url, title, uploaded_by)
VALUES (
    '88888888-8888-8888-8888-888888888801',
    '66666666-6666-6666-6666-666666666601',
    'contract',
    'https://example.com/contract.pdf',
    'Договор',
    '55555555-5555-5555-5555-555555555501'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO notifications (id, organization_id, user_id, kind, title, body)
VALUES (
    '99999999-9999-9999-9999-999999999901',
    '11111111-1111-1111-1111-111111111111',
    '55555555-5555-5555-5555-555555555501',
    'renewal',
    'Notion Enterprise истекает через 30 дней',
    NULL
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_notification_settings (user_id, reminder_days, email_enabled)
VALUES ('55555555-5555-5555-5555-555555555501', ARRAY[7, 14, 30], true)
ON CONFLICT (user_id) DO UPDATE SET
    reminder_days = EXCLUDED.reminder_days,
    email_enabled = EXCLUDED.email_enabled;
