export function canSend(scope: string | undefined): boolean {
  return scope === "send" || scope === "full";
}

export function canConfigure(scope: string | undefined): boolean {
  return scope === "full";
}

export function accessLabel(scope: string | undefined): string {
  if (scope === "full") {
    return "Full access";
  }
  if (scope === "send") {
    return "Can send";
  }
  return "View only";
}
