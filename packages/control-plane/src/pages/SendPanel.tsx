import { MutedText } from "../components/ui";
import { SendComposer } from "./send/SendComposer";
import { SendResultPanel } from "./send/SendResult";
import { SendReview } from "./send/SendReview";
import { useSendWorkflow } from "./send/useSendWorkflow";

export function SendPanel({ slug, projectName, canSend }: { slug: string; projectName: string; canSend: boolean }) {
  const workflow = useSendWorkflow({ slug, canSend });

  if (!canSend) {
    return <MutedText>This key cannot send messages.</MutedText>;
  }

  if (workflow.step === "result" && workflow.result) {
    return (
      <SendResultPanel
        slug={slug}
        result={workflow.result}
        notification={workflow.notificationResult.data}
        batch={workflow.batchResult.data}
        broadcast={workflow.broadcastResult.data}
        broadcastBatch={workflow.broadcastBatchResult.data}
        onSendAnother={workflow.sendAnother}
      />
    );
  }

  if (workflow.step === "review") {
    return <SendReview workflow={workflow} projectName={projectName} slug={slug} />;
  }

  return <SendComposer workflow={workflow} projectName={projectName} />;
}
