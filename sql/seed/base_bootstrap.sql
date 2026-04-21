INSERT INTO organizations (id, name, slug, default_currency)
VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Starter Corp', 'starter', 'RUB')
ON CONFLICT (id) DO NOTHING;

INSERT INTO departments (id, organization_id, name, code)
VALUES
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Разработка', 'dev'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Маркетинг', 'mkt'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb003', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Операции', 'ops')
ON CONFLICT (id) DO NOTHING;

INSERT INTO roles (id, organization_id, code, name, permissions)
VALUES
    ('cccccccc-cccc-cccc-cccc-000000000001', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'superadmin', 'Суперадмин', '[]'::jsonb),
    ('cccccccc-cccc-cccc-cccc-000000000002', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'admin', 'Администратор', '[]'::jsonb),
    ('cccccccc-cccc-cccc-cccc-000000000003', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'manager', 'Модератор', '[]'::jsonb),
    ('cccccccc-cccc-cccc-cccc-000000000004', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'employee', 'Сотрудник', '[]'::jsonb)
ON CONFLICT (organization_id, code) DO NOTHING;

INSERT INTO subscription_categories (id, organization_id, name, slug)
VALUES
    ('dddddddd-dddd-dddd-dddd-dddddddd0001', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Коммуникации', 'communications'),
    ('dddddddd-dddd-dddd-dddd-dddddddd0002', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Разработка', 'development'),
    ('dddddddd-dddd-dddd-dddd-dddddddd0003', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Офис', 'office')
ON CONFLICT (organization_id, slug) DO NOTHING;

INSERT INTO users (
    id, organization_id, email, password_hash, full_name, department_id, is_active
)
VALUES
    (
        'eeeeeeee-eeee-eeee-eeee-eeeeeeee0001',
        'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        'admin@starter.local',
        crypt('password', gen_salt('bf')),
        'Системный Администратор',
        'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001',
        true
    ),
    (
        'eeeeeeee-eeee-eeee-eeee-eeeeeeee0002',
        'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        'moderator@starter.local',
        crypt('password', gen_salt('bf')),
        'Системный Модератор',
        'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002',
        true
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (user_id, role_id)
VALUES
    ('eeeeeeee-eeee-eeee-eeee-eeeeeeee0001', 'cccccccc-cccc-cccc-cccc-000000000001'),
    ('eeeeeeee-eeee-eeee-eeee-eeeeeeee0001', 'cccccccc-cccc-cccc-cccc-000000000002'),
    ('eeeeeeee-eeee-eeee-eeee-eeeeeeee0002', 'cccccccc-cccc-cccc-cccc-000000000003')
ON CONFLICT (user_id, role_id) DO NOTHING;

DO $$
DECLARE
    i int;
    uid uuid;
    dep uuid;
BEGIN
    FOR i IN 1..40 LOOP
        uid := ('fffffff0-0000-0000-0000-' || lpad(i::text, 12, '0'))::uuid;
        dep := CASE
            WHEN i % 3 = 1 THEN 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001'::uuid
            WHEN i % 3 = 2 THEN 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002'::uuid
            ELSE 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb003'::uuid
        END;

        INSERT INTO users (id, organization_id, email, password_hash, full_name, department_id, is_active)
        VALUES (
            uid,
            'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
            ('user' || lpad(i::text, 2, '0') || '@starter.local')::citext,
            crypt('password', gen_salt('bf')),
            'Пользователь ' || i,
            dep,
            true
        )
        ON CONFLICT (id) DO NOTHING;

        INSERT INTO user_roles (user_id, role_id)
        VALUES (uid, 'cccccccc-cccc-cccc-cccc-000000000004')
        ON CONFLICT (user_id, role_id) DO NOTHING;
    END LOOP;
END $$;

INSERT INTO user_notification_settings (user_id, reminder_days, email_enabled)
VALUES
    ('eeeeeeee-eeee-eeee-eeee-eeeeeeee0001', ARRAY[7, 14, 30]::integer[], true),
    ('eeeeeeee-eeee-eeee-eeee-eeeeeeee0002', ARRAY[7, 14, 30]::integer[], true)
ON CONFLICT (user_id) DO UPDATE SET
    reminder_days = EXCLUDED.reminder_days,
    email_enabled = EXCLUDED.email_enabled;

INSERT INTO exchange_rates (base_currency, quote_currency, rate, valid_on)
VALUES ('USD', 'RUB', 92.50000000, CURRENT_DATE)
ON CONFLICT (base_currency, quote_currency, valid_on) DO NOTHING;

INSERT INTO subscriptions (
    id, organization_id, category_id, name, status, billing_cycle, cost_amount, cost_currency,
    next_payment_on, renewal_reminder_days, owner_department_id, metadata
)
VALUES
    ('11111111-2222-3333-4444-000000000001', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0001', 'Slack Pro', 'active', 'month', 5500, 'RUB', current_date + 30, ARRAY[7,14,30], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000002', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0001', 'Zoom Business', 'active', 'month', 7900, 'RUB', current_date + 30, ARRAY[7,14,30], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000003', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0002', 'GitHub Team', 'active', 'year', 120000, 'RUB', current_date + 365, ARRAY[30,60,90], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000004', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0002', 'Jira Premium', 'active', 'month', 15000, 'RUB', current_date + 30, ARRAY[7,14,30], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000005', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0003', 'Google Workspace', 'active', 'month', 8900, 'RUB', current_date + 30, ARRAY[7,14,30], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb003', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000006', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0003', 'Microsoft 365', 'active', 'year', 98000, 'RUB', current_date + 365, ARRAY[30,60,90], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb003', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000007', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0002', 'Notion Team', 'active', 'month', 4300, 'RUB', current_date + 30, ARRAY[7,14,30], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb001', '{}'::jsonb),
    ('11111111-2222-3333-4444-000000000008', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'dddddddd-dddd-dddd-dddd-dddddddd0001', 'Telegram Premium', 'active', 'year', 54000, 'RUB', current_date + 365, ARRAY[30,60,90], 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbb002', '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_payments (id, subscription_id, amount, currency, paid_on)
VALUES
    ('aaaaaaaa-1111-1111-1111-000000000001', '11111111-2222-3333-4444-000000000001', 5500, 'RUB', current_date - 10),
    ('aaaaaaaa-1111-1111-1111-000000000002', '11111111-2222-3333-4444-000000000003', 10000, 'RUB', current_date - 5)
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_documents (id, subscription_id, type, file_url, title, uploaded_by)
VALUES
    (
        'aaaaaaaa-2222-2222-2222-000000000001',
        '11111111-2222-3333-4444-000000000001',
        'contract',
        'https://example.com/slack-contract.pdf',
        'Договор Slack',
        'eeeeeeee-eeee-eeee-eeee-eeeeeeee0001'
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO subscription_user_assignments (id, subscription_id, user_id, seat_count)
VALUES
    ('aaaaaaaa-3333-3333-3333-000000000001', '11111111-2222-3333-4444-000000000001', 'fffffff0-0000-0000-0000-000000000001', 1),
    ('aaaaaaaa-3333-3333-3333-000000000002', '11111111-2222-3333-4444-000000000001', 'fffffff0-0000-0000-0000-000000000002', 1),
    ('aaaaaaaa-3333-3333-3333-000000000003', '11111111-2222-3333-4444-000000000002', 'fffffff0-0000-0000-0000-000000000003', 1),
    ('aaaaaaaa-3333-3333-3333-000000000004', '11111111-2222-3333-4444-000000000003', 'fffffff0-0000-0000-0000-000000000004', 1),
    ('aaaaaaaa-3333-3333-3333-000000000005', '11111111-2222-3333-4444-000000000004', 'fffffff0-0000-0000-0000-000000000005', 1)
ON CONFLICT (id) DO NOTHING;

INSERT INTO notifications (id, organization_id, user_id, kind, title, body)
VALUES
    (
        'aaaaaaaa-4444-4444-4444-000000000001',
        'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        'eeeeeeee-eeee-eeee-eeee-eeeeeeee0001',
        'system',
        'Добро пожаловать в Starter Corp',
        'Используйте admin@starter.local / password для входа (slug: starter).'
    ),
    (
        'aaaaaaaa-4444-4444-4444-000000000002',
        'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        'eeeeeeee-eeee-eeee-eeee-eeeeeeee0001',
        'renewal',
        'Напоминание о продлении',
        'Проверьте даты продления подписок в разделе «Подписки».'
    )
ON CONFLICT (id) DO NOTHING;
