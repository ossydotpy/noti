import { useState, type FormEvent } from "react";
import { Button, ErrorBanner, Field, TextInput } from "../components/ui";

export function LoginForm({ onSubmit, error }: { onSubmit: (apiKey: string) => Promise<void>; error: string | null }) {
  const [apiKey, setApiKey] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setSubmitting(true);
    try {
      await onSubmit(apiKey.trim());
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <ErrorBanner message={error} />
      <Field label="Your sign-in key">
        <TextInput
          type="password"
          autoComplete="current-password"
          placeholder="ns_admin_..."
          value={apiKey}
          onChange={(event) => setApiKey(event.target.value)}
          required
        />
      </Field>
      <Button type="submit" variant="primary" disabled={submitting || apiKey.trim() === ""} className="w-full">
        {submitting ? "Signing in..." : "Sign in"}
      </Button>
    </form>
  );
}
