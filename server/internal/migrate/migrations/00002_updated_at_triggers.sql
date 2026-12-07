-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER projects_set_updated_at BEFORE UPDATE ON projects FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER api_keys_set_updated_at BEFORE UPDATE ON api_keys FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER providers_set_updated_at BEFORE UPDATE ON providers FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER templates_set_updated_at BEFORE UPDATE ON templates FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER subscribers_set_updated_at BEFORE UPDATE ON subscribers FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER devices_set_updated_at BEFORE UPDATE ON devices FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER topics_set_updated_at BEFORE UPDATE ON topics FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER topic_subscriptions_set_updated_at BEFORE UPDATE ON topic_subscriptions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER notifications_set_updated_at BEFORE UPDATE ON notifications FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER deliveries_set_updated_at BEFORE UPDATE ON deliveries FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER in_app_notifications_set_updated_at BEFORE UPDATE ON in_app_notifications FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER subscriber_refresh_tokens_set_updated_at BEFORE UPDATE ON subscriber_refresh_tokens FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER idempotency_keys_set_updated_at BEFORE UPDATE ON idempotency_keys FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER projects_set_updated_at ON projects;
DROP TRIGGER api_keys_set_updated_at ON api_keys;
DROP TRIGGER providers_set_updated_at ON providers;
DROP TRIGGER templates_set_updated_at ON templates;
DROP TRIGGER subscribers_set_updated_at ON subscribers;
DROP TRIGGER devices_set_updated_at ON devices;
DROP TRIGGER topics_set_updated_at ON topics;
DROP TRIGGER topic_subscriptions_set_updated_at ON topic_subscriptions;
DROP TRIGGER notifications_set_updated_at ON notifications;
DROP TRIGGER deliveries_set_updated_at ON deliveries;
DROP TRIGGER in_app_notifications_set_updated_at ON in_app_notifications;
DROP TRIGGER subscriber_refresh_tokens_set_updated_at ON subscriber_refresh_tokens;
DROP TRIGGER idempotency_keys_set_updated_at ON idempotency_keys;
DROP FUNCTION set_updated_at();
