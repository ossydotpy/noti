-- +goose Up
ALTER TABLE subscribers ADD CONSTRAINT subscribers_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE devices ADD CONSTRAINT devices_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE topics ADD CONSTRAINT topics_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE templates ADD CONSTRAINT templates_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE providers ADD CONSTRAINT providers_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE notifications ADD CONSTRAINT notifications_project_id_id_key UNIQUE (project_id, id);

ALTER TABLE devices DROP CONSTRAINT devices_subscriber_id_fkey;
ALTER TABLE devices ADD CONSTRAINT devices_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;

ALTER TABLE topic_subscriptions DROP CONSTRAINT topic_subscriptions_topic_id_fkey;
ALTER TABLE topic_subscriptions DROP CONSTRAINT topic_subscriptions_subscriber_id_fkey;
ALTER TABLE topic_subscriptions ADD CONSTRAINT topic_subscriptions_topic_project_fkey FOREIGN KEY (project_id, topic_id) REFERENCES topics(project_id, id) ON DELETE CASCADE;
ALTER TABLE topic_subscriptions ADD CONSTRAINT topic_subscriptions_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;

ALTER TABLE notifications DROP CONSTRAINT notifications_subscriber_id_fkey;
ALTER TABLE notifications DROP CONSTRAINT notifications_template_id_fkey;
ALTER TABLE notifications ADD CONSTRAINT notifications_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;
ALTER TABLE notifications ADD CONSTRAINT notifications_template_project_fkey FOREIGN KEY (project_id, template_id) REFERENCES templates(project_id, id) ON DELETE SET NULL (template_id);

ALTER TABLE deliveries DROP CONSTRAINT deliveries_notification_id_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_subscriber_id_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_device_id_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_provider_id_fkey;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_notification_project_fkey FOREIGN KEY (project_id, notification_id) REFERENCES notifications(project_id, id) ON DELETE CASCADE;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_device_project_fkey FOREIGN KEY (project_id, device_id) REFERENCES devices(project_id, id) ON DELETE SET NULL (device_id);
ALTER TABLE deliveries ADD CONSTRAINT deliveries_provider_project_fkey FOREIGN KEY (project_id, provider_id) REFERENCES providers(project_id, id) ON DELETE SET NULL (provider_id);

ALTER TABLE in_app_notifications DROP CONSTRAINT in_app_notifications_subscriber_id_fkey;
ALTER TABLE in_app_notifications DROP CONSTRAINT in_app_notifications_notification_id_fkey;
ALTER TABLE in_app_notifications ADD CONSTRAINT in_app_notifications_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;
ALTER TABLE in_app_notifications ADD CONSTRAINT in_app_notifications_notification_project_fkey FOREIGN KEY (project_id, notification_id) REFERENCES notifications(project_id, id) ON DELETE CASCADE;

ALTER TABLE subscriber_refresh_tokens DROP CONSTRAINT subscriber_refresh_tokens_subscriber_id_fkey;
ALTER TABLE subscriber_refresh_tokens ADD CONSTRAINT subscriber_refresh_tokens_subscriber_project_fkey FOREIGN KEY (project_id, subscriber_id) REFERENCES subscribers(project_id, id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE subscriber_refresh_tokens DROP CONSTRAINT subscriber_refresh_tokens_subscriber_project_fkey;
ALTER TABLE subscriber_refresh_tokens ADD CONSTRAINT subscriber_refresh_tokens_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;

ALTER TABLE in_app_notifications DROP CONSTRAINT in_app_notifications_notification_project_fkey;
ALTER TABLE in_app_notifications DROP CONSTRAINT in_app_notifications_subscriber_project_fkey;
ALTER TABLE in_app_notifications ADD CONSTRAINT in_app_notifications_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;
ALTER TABLE in_app_notifications ADD CONSTRAINT in_app_notifications_notification_id_fkey FOREIGN KEY (notification_id) REFERENCES notifications(id) ON DELETE CASCADE;

ALTER TABLE deliveries DROP CONSTRAINT deliveries_provider_project_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_device_project_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_subscriber_project_fkey;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_notification_project_fkey;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_notification_id_fkey FOREIGN KEY (notification_id) REFERENCES notifications(id) ON DELETE CASCADE;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE SET NULL;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES providers(id) ON DELETE SET NULL;

ALTER TABLE notifications DROP CONSTRAINT notifications_template_project_fkey;
ALTER TABLE notifications DROP CONSTRAINT notifications_subscriber_project_fkey;
ALTER TABLE notifications ADD CONSTRAINT notifications_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;
ALTER TABLE notifications ADD CONSTRAINT notifications_template_id_fkey FOREIGN KEY (template_id) REFERENCES templates(id) ON DELETE SET NULL;

ALTER TABLE topic_subscriptions DROP CONSTRAINT topic_subscriptions_subscriber_project_fkey;
ALTER TABLE topic_subscriptions DROP CONSTRAINT topic_subscriptions_topic_project_fkey;
ALTER TABLE topic_subscriptions ADD CONSTRAINT topic_subscriptions_topic_id_fkey FOREIGN KEY (topic_id) REFERENCES topics(id) ON DELETE CASCADE;
ALTER TABLE topic_subscriptions ADD CONSTRAINT topic_subscriptions_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;

ALTER TABLE devices DROP CONSTRAINT devices_subscriber_project_fkey;
ALTER TABLE devices ADD CONSTRAINT devices_subscriber_id_fkey FOREIGN KEY (subscriber_id) REFERENCES subscribers(id) ON DELETE CASCADE;

ALTER TABLE notifications DROP CONSTRAINT notifications_project_id_id_key;
ALTER TABLE providers DROP CONSTRAINT providers_project_id_id_key;
ALTER TABLE templates DROP CONSTRAINT templates_project_id_id_key;
ALTER TABLE topics DROP CONSTRAINT topics_project_id_id_key;
ALTER TABLE devices DROP CONSTRAINT devices_project_id_id_key;
ALTER TABLE subscribers DROP CONSTRAINT subscribers_project_id_id_key;
