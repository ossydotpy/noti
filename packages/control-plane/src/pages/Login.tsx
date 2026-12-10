import { Bell } from "@phosphor-icons/react";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../auth/AuthContext";
import { Card, MutedText } from "../components/ui";
import { errorMessage } from "../components/ui";
import { LoginForm } from "./LoginForm";

export function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(apiKey: string) {
    setError(null);
    try {
      await login(apiKey);
      navigate("/", { replace: true });
    } catch (caught) {
      setError(errorMessage(caught));
    }
  }

  return (
    <div className="dark flex h-dvh flex-col overflow-hidden bg-deep px-2 pb-2 text-foreground">
      <header className="flex h-11 shrink-0 items-center px-2">
        <span className="flex h-7 items-center gap-2 px-1.5 text-[13px] font-[530]">
          <span className="grid size-[18px] place-items-center rounded-[5px] bg-white/[0.08] shadow-[inset_0_0_0_0.5px_rgba(255,255,255,0.1)]">
            <Bell size={11} weight="fill" />
          </span>
          noti
        </span>
        <span aria-hidden className="mx-1 h-3.5 w-px bg-white/[0.08]" />
        <span className="text-[13px] text-faint">control plane</span>
      </header>
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-t-[10px] rounded-b-[14px] bg-background shadow-[var(--shadow-raised)]">
        <main className="flex flex-1 items-center justify-center overflow-y-auto px-6 pb-16">
          <div className="w-full max-w-[380px]">
            <h1 className="text-[21px] font-[530] leading-6 tracking-[-0.01em] text-foreground">Welcome to noti</h1>
            <MutedText className="mt-1.5">Sign in to manage your projects and the messages they send.</MutedText>
            <Card className="mt-6 p-5">
              <LoginForm onSubmit={handleSubmit} error={error} />
            </Card>
            <p className="mt-4 text-[12px] leading-[18px] text-faint">
              No key yet? Ask whoever set up this server, or create one with{" "}
              <code className="font-mono text-[11px] text-muted-foreground">noti admin create</code>. You stay signed in for two hours, and the key itself
              never stays in your browser.
            </p>
          </div>
        </main>
      </div>
    </div>
  );
}
