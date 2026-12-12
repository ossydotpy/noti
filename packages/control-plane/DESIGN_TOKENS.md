# Design tokens

One file defines every design value: `src/index.css`. Raw hex values live only in its `:root` block. Components use token classes. `pnpm --filter control-plane check:tokens` fails the build on a banned arbitrary value.

## Type

| Token | Size | Line height | Use |
| --- | --- | --- | --- |
| `text-display` | 24px | 28px | Page titles |
| `text-title` | 16px | 20px | Panel and section titles |
| `text-body` | 14px | 20px | Default text, controls, buttons |
| `text-caption` | 13px | 20px | Labels, hints, timestamps, mono |
| `text-badge` | 12px | 16px | Badges only |

The token owns line height. Do not add `leading-*` beside a text token. Exceptions: `leading-none` on badges, `leading-6` on the code textarea.

Weights: `font-semibold` for titles, buttons, and labels. Regular weight for body text.

## Colour

- Surfaces: `bg-background`, `bg-deep`, `bg-card`, `bg-field`, `bg-field-hover`.
- Fill (white alpha): `bg-fill-subtle` 4%, `bg-fill` 7%, `bg-fill-strong` 12%.
- Lines: `border-line` 14%, `border-line-strong` 25%, `ring-focus` and `border-focus` 40%.
- Text: `text-foreground`, `text-muted-foreground`, `text-faint`.
- Status: `danger`, `success`, and `warning`, each with `-surface` and `-border` forms.

## Shape and elevation

- Radius: `rounded-md` and `rounded-lg` from the base scale. `rounded-badge`, `rounded-chip`, `rounded-panel`, `rounded-panel-lg` for the fixed small radii.
- Shadow: `shadow-lift` for raised buttons, `shadow-raised` for the app shell, `shadow-dialog` for dialogs.

## Motion

- `duration-fast` is 85ms. Colour and press transitions use it. `duration-snap` is 120ms for exits.
- `ease-out` is the custom strong curve from the token file. Enter and exit use it.
- Buttons scale to 0.97 on press. Dialogs enter at 200ms from scale 0.95 with opacity. Dialogs keep centre origin. Popovers do not exist in this UI.
- Stage and Disclosure bodies share one motion: height and content move together at 200ms on open, content fades out at 120ms on close. Both retarget mid-flight. No stagger exists between stages or inside a stage body.
- A stage auto-opens the next step only after focus leaves the current stage. `Stage` reports that moment through `onCommit`. A focused stage never collapses under the user.
- Step panels swap with a 200ms fade and 4px rise. Forward steps rise from below. Back steps drop from above.
- Reduced motion removes transform and position motion. Opacity and colour fade at 120ms instead.

## Staged disclosure

- `Stage` in `ui.tsx` runs ordered steps: number chip, title, summary, chevron. A completed stage shows a check. A locked stage shows the missing prerequisite instead of a button.
- Only one stage body opens at a time. The first incomplete stage opens by default. Completed stages collapse to their summary. Click a header to reopen it.
- Collapsed stage bodies stay mounted with `inert`. Keyboard and assistive tech skip them. Values stay in caller state.
- `Disclosure` in `ui.tsx` holds optional detail inside a stage or form: Priority and fallback options, image link, app data, and in-app overrides. Its summary names non-default values. Default state shows no summary.
- `Reveal` in `ui.tsx` is the shared grid-and-fade motion behind Stage and Disclosure bodies. Row expansions (Activity) use it directly.
- The send composer and the message form share this pattern. Send stages: Audience, Channels, Message. Message stages: Message, Send it as, Name it.

## Rules

- Add a value once, in `index.css`. Then use the token class.
- Do not write hex, `white/[…]`, `text-[…px]`, `font-[…]`, `shadow-[…]`, `rounded-[…]`, or `duration-[…]` in a component.
- Use primitives from `src/components/ui.tsx` before hand-rolled markup: `Button`, `Card`, `Badge`, `Field`, inputs, `ChoiceCard`, `Stage`, `Disclosure`, `Reveal`, `ErrorBanner`, `WarningBanner`.
- Focus on a choice card uses `has-focus-visible` ring. Add it to any new label that wraps a control.
- `src/components/MessagePreview.tsx` is exempt. Its phone interior depicts a real device UI, not app UI. Its chrome (toggle, frame transitions) uses tokens.
