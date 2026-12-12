import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import type { PreviewMessage } from "./MessagePreview";
import type { TemplateChannel } from "../templateChannel";

export interface PreviewRailState {
  message: PreviewMessage;
  channel: TemplateChannel;
}

interface PreviewRailContextValue {
  preview: PreviewRailState | null;
  setPreview: (preview: PreviewRailState | null) => void;
}

const PreviewRailContext = createContext<PreviewRailContextValue | null>(null);

function usePreviewRailContext(): PreviewRailContextValue {
  const context = useContext(PreviewRailContext);
  if (!context) {
    throw new Error("PreviewRailProvider is missing.");
  }
  return context;
}

export function PreviewRailProvider({ children }: { children: ReactNode }) {
  const [preview, setPreview] = useState<PreviewRailState | null>(null);
  return <PreviewRailContext.Provider value={{ preview, setPreview }}>{children}</PreviewRailContext.Provider>;
}

export function usePublishPreview(preview: PreviewRailState | null): void {
  const { setPreview } = usePreviewRailContext();
  useEffect(() => {
    setPreview(preview);
  }, [setPreview, preview]);
  useEffect(() => () => setPreview(null), [setPreview]);
}

export function usePreviewRailState(): PreviewRailState | null {
  return usePreviewRailContext().preview;
}
