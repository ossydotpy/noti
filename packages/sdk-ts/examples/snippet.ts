import { Noti, NotiError } from "../src/index.js";

export async function runExample(): Promise<string> {
  const noti = new Noti({
    apiKey: "ns_live_example",
    baseUrl: "https://api.example.test",
  });
  try {
    const subscriber = await noti.subscribers.upsert({
      externalId: "user_123",
      firstName: "Ada",
      email: null,
    });
    const notification = await noti.notifications.send({
      subscriberExternalId: subscriber.externalId,
      channels: ["push", "in_app"],
      content: { title: "Hi", body: "Hello", imageUrl: null },
      idempotencyKey: "example-send-1",
      inApp: { category: "info", actionUrl: null },
    });
    const detail = await noti.notifications.get(notification.id);
    const topicResult = await noti.topics.send({
      slug: "news",
      channels: ["push"],
      content: { title: "News", body: "Hello subscribers" },
    });
    const session = await noti.inApp.createSession({
      subscriberExternalId: subscriber.externalId,
    });
    const revoked = await noti.inApp.revokeSession({
      subscriberExternalId: subscriber.externalId,
    });
    return [
      detail.id,
      String(topicResult.notificationIds.length),
      session.tokenType,
      String(revoked.revokedCount),
    ].join(":");
  } catch (error) {
    if (error instanceof NotiError) {
      if (error.fields !== undefined) {
        return Object.keys(error.fields).join(",");
      }
      if (error.code === "network_error") {
        return "network";
      }
      return error.detail;
    }
    throw error;
  }
}
