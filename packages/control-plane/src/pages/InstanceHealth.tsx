import { useQuery } from "@tanstack/react-query";
import { getInstanceHealth } from "../api/client";
import { Badge, Card, PanelTitle, ErrorBanner, MutedText, PageHeader, StatRow, errorMessage } from "../components/ui";

export function InstanceHealthPage() {
  const health = useQuery({ queryKey: ["instance-health"], queryFn: getInstanceHealth });

  if (health.isLoading) {
    return <MutedText>Checking how things are running...</MutedText>;
  }
  if (health.error) {
    return <ErrorBanner message={errorMessage(health.error)} />;
  }
  const data = health.data;
  if (!data) {
    return <MutedText>We could not load the system status.</MutedText>;
  }
  const status = data.status;
  const doctor = data.doctor;

  return (
    <div className="space-y-8">
      <PageHeader
        title="System status"
        caption="How this noti instance is running right now."
        meta={<Badge tone={doctor.ok ? "green" : "red"}>{doctor.ok ? "All checks passed" : "Some checks need attention"}</Badge>}
      />
      <Card className="p-4">
        <PanelTitle>At a glance</PanelTitle>
        <dl className="mt-2">
          <StatRow
            label="Database connection"
            value={status.database.reachable ? `Connected (${status.database.latency_ms}ms)` : "Not connected"}
          />
          <StatRow
            label="App updates installed"
            value={`${status.migrations.applied} of ${status.migrations.latest}${status.migrations.up_to_date ? " — up to date" : " — not finished"}`}
          />
          <StatRow label="Projects" value={String(status.projects)} />
          <StatRow label="People receiving messages" value={String(status.subscribers)} />
          <StatRow label="Sending keys in use" value={String(status.api_keys.live)} />
          <StatRow label="Sending keys turned off" value={String(status.api_keys.revoked)} />
          <StatRow label="Messages that could not be delivered" value={String(status.deliveries_failed)} />
          <StatRow
            label="Messages in progress"
            value={`${status.notifications.scheduled} scheduled · ${status.notifications.pending} waiting · ${status.notifications.processing} sending now`}
          />
        </dl>
      </Card>
      <Card className="p-4">
        <PanelTitle>Setup checks</PanelTitle>
        <div className="mt-3 overflow-x-auto">
          <table className="w-full text-left">
            <thead>
              <tr className="border-b border-white/[0.16] text-[13px] leading-5 text-faint">
                <th className="pb-2 pr-4 font-[600]">What is checked</th>
                <th className="pb-2 pr-4 font-[600]">Status</th>
                <th className="pb-2 font-[600]">Details</th>
              </tr>
            </thead>
            <tbody>
              {(doctor.checks ?? []).map((check) => (
                <tr key={check.name} className="border-b border-white/[0.14] last:border-b-0">
                  <td className="py-2.5 pr-4 font-mono text-[13px] text-foreground-secondary">{check.name}</td>
                  <td className="py-2.5 pr-4">
                    <Badge tone={check.status === "pass" ? "green" : check.status === "warn" ? "amber" : "red"}>
                      {check.status === "pass" ? "Passed" : check.status === "warn" ? "Warning" : "Problem"}
                    </Badge>
                  </td>
                  <td className="py-2.5 text-[14px] leading-5 text-muted-foreground">{check.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
