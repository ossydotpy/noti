import { useEffect, useRef } from "react";
import { MutedText } from "../components/ui";
import { SendComposer } from "./send/SendComposer";
import { SendResultPanel } from "./send/SendResult";
import { SendReview } from "./send/SendReview";
import type { Step } from "./send/types";
import { useSendWorkflow } from "./send/useSendWorkflow";

const stepOrder: Record<Step, number> = { compose: 0, review: 1, result: 2 };

export function SendPanel({ slug, projectName, canSend }: { slug: string; projectName: string; canSend: boolean }) {
  const workflow = useSendWorkflow({ slug, canSend });
  const previousStep = useRef<Step>(workflow.step);
  const movingForward = stepOrder[workflow.step] >= stepOrder[previousStep.current];

  useEffect(() => {
    previousStep.current = workflow.step;
  }, [workflow.step]);

  if (!canSend) {
    return <MutedText>This key cannot send messages.</MutedText>;
  }

  const panel =
    workflow.step === "result" && workflow.result ? (
      <SendResultPanel
        slug={slug}
        result={workflow.result}
        notification={workflow.notificationResult.data}
        batch={workflow.batchResult.data}
        broadcast={workflow.broadcastResult.data}
        broadcastBatch={workflow.broadcastBatchResult.data}
        onSendAnother={workflow.sendAnother}
      />
    ) : workflow.step === "review" ? (
      <SendReview workflow={workflow} projectName={projectName} slug={slug} />
    ) : (
      <SendComposer workflow={workflow} projectName={projectName} />
    );

  return (
    <div
      key={workflow.step}
      className={`animate-in fade-in duration-200 ease-out motion-reduce:animate-none ${
        movingForward ? "slide-in-from-bottom-1" : "slide-in-from-top-1"
      }`}
    >
      {panel}
    </div>
  );
}
