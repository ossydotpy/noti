import { MessagePreview } from "../../components/MessagePreview";
import { Button, Card, ErrorBanner, Field, MutedText, PanelTitle, TextInput, errorMessage } from "../../components/ui";
import { channelLabels } from "./types";
import type { SendWorkflow } from "./useSendWorkflow";

export function SendReview({ workflow, projectName, slug }: { workflow: SendWorkflow; projectName: string; slug: string }) {
  const {
    audience,
    externalID,
    topicSlug,
    confirmSlug,
    setConfirmSlug,
    setStep,
    error,
    reviewPreview,
    audienceCount,
    smsReach,
    fallbackSMSReach,
    canSubmit,
    send,
    previewTitle,
    previewBody,
    sourceImage,
    templateChannel,
  } = workflow;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <PanelTitle>Review the send</PanelTitle>
          <MutedText className="mt-1">Check the audience and the message once more. Sending starts the real delivery.</MutedText>
        </div>
        <Button onClick={() => setStep("compose")}>Back to edit</Button>
      </div>
      <ErrorBanner message={error} />
      {reviewPreview.error ? <ErrorBanner message={errorMessage(reviewPreview.error)} /> : null}
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <Card className="space-y-4 p-4">
          <div>
            <div className="text-[13px] font-[530] leading-5 text-foreground">Audience</div>
            <p className="mt-1 text-[13px] leading-5 text-muted-foreground">
              {audience === "subscriber" ? `One person: ${externalID.trim()}` : audience === "topic" ? `Topic: ${topicSlug}` : "Everyone in this project"}
            </p>
          </div>
          <div>
            <div className="text-[13px] font-[530] leading-5 text-foreground">Reach</div>
            <p className="mt-1 text-[13px] leading-5 text-muted-foreground">Creates {audienceCount} notification{audienceCount === 1 ? "" : "s"}.</p>
            <ul className="mt-2 space-y-1 text-[13px] leading-5 text-foreground-secondary">
              {(reviewPreview.data?.channels ?? []).map((entry) => (
                <li key={entry.channel}>
                  {channelLabels[entry.channel]}: {entry.recipient_count} recipient{entry.recipient_count === 1 ? "" : "s"}
                </li>
              ))}
            </ul>
          </div>
          {smsReach > 0 ? (
            <div className="rounded-md bg-[#f5c451]/10 px-3 py-2 text-[13px] leading-5 text-[#f5c451] ring-1 ring-[#f5c451]/25">
              This sends {smsReach} text message{smsReach === 1 ? "" : "s"}. Text messages cost money.
            </div>
          ) : null}
          {fallbackSMSReach > 0 ? (
            <div className="rounded-md bg-[#f5c451]/10 px-3 py-2 text-[13px] leading-5 text-[#f5c451] ring-1 ring-[#f5c451]/25">
              If push fails, this can send up to {fallbackSMSReach} text message{fallbackSMSReach === 1 ? "" : "s"}. Text messages cost money.
            </div>
          ) : null}
          {audience === "all" ? (
            <Field label={`Type ${slug} to confirm`} hint="Everyone is the largest audience. Typing the project short name prevents a wrong click.">
              <TextInput value={confirmSlug} onChange={(event) => setConfirmSlug(event.target.value)} className="font-mono" />
            </Field>
          ) : null}
          <div className="flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-4">
            <Button variant="primary" disabled={!canSubmit || send.isPending} onClick={() => send.mutate()}>
              {send.isPending ? "Sending..." : "Send now"}
            </Button>
            <MutedText className="text-xs">Messages go out immediately.</MutedText>
          </div>
        </Card>
        <div className="rounded-md bg-[#1b1b1b] p-4 ring-1 ring-white/[0.06]">
          <div className="text-[12px] font-[530] leading-4 text-faint">Preview</div>
          <div className="mt-3">
            <MessagePreview message={{ appName: projectName, title: previewTitle, body: previewBody, imageUrl: sourceImage }} channel={templateChannel} />
          </div>
        </div>
      </div>
    </div>
  );
}
