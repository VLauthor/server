DROP VIEW IF EXISTS v_department_subscription_spend;

DROP TABLE IF EXISTS password_support_requests;

DROP INDEX IF EXISTS uq_departments_org_name_lower;

DROP FUNCTION IF EXISTS refresh_subscription_status(UUID);
DROP FUNCTION IF EXISTS subscription_days_until_renewal(UUID);
DROP FUNCTION IF EXISTS set_updated_at() CASCADE;

DROP TABLE IF EXISTS integrations;
DROP TABLE IF EXISTS exchange_rates;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS user_notification_settings;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS subscription_documents;
DROP TABLE IF EXISTS subscription_payments;
DROP TABLE IF EXISTS subscription_user_assignments;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS subscription_categories;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS organizations;

DROP EXTENSION IF EXISTS citext;
DROP EXTENSION IF EXISTS pgcrypto;
