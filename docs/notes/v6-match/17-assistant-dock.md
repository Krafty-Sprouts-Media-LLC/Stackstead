# G3: the Assistant dock (audit items 14 and 49)

Step G3 of the v6 gap order. Brief: `14-gap-audit.md` item 14, plus the frame note that the dock runs the full height.

## What changed

- **Full height.** The dock sits beside the page for the whole screen height, not below the top bar. The top bar narrows to meet it. The dock is now a sibling of the page column in `shell/shell.tsx`, so it stretches with the frame. On narrower screens it still overlays from the right (and fills the screen on a phone).
- **Ask and Waiting tabs.** A two-tab control in the dock header, as v6's `.seg`. Waiting shows its count when there are suggestions.
- **Suggestion chips** above the question box. Two about the page on screen when there is one, otherwise "What needs me today?", "Which server should my next app go on?" and "What is the Stackstead way?". Each asks straight away.
- **Placeholder** "Ask about your apps and servers", as v6.
- **Waiting list.** v6's intro line ("Changes I would make, waiting for your OK…") and the approve-or-decline cards. The control server does not send suggestions yet, so the list is empty and reads "Nothing is waiting for you." When suggestions arrive, the Approve and Decline buttons render greyed with "Coming soon" until the approval path exists.
- **Kept from live:** Recent conversations, New conversation, the spend line for owners and admins, and the "Looks only" footer.

## Owner review (#544)

- **"You are on <page>"** opens the Ask tab when nothing has been asked yet (page label, plus the subject when there is one).
- **Coming soon.** The Waiting tab's Approve and Decline buttons show greyed with "Coming soon" when there is nothing to approve, and beside each card when there is. The sidebar's Assistant entry shows a greyed "0" with the tooltip "Waiting for your OK: coming soon" until suggestions exist.
- **Kept:** Recent conversations and the spend line (owner's call).

## Not done here

- Answers do not carry action buttons that wait for an OK. Live answers have none yet; they arrive with the approval path.
- The approve path and the suggestion source are not built.

## Checks

- `npx biome check src`: one warning, in a file this change does not touch.
- `npx tsc -b`, `npx vitest run` (62 files, 492 tests, including a new dock test for the Waiting tab and a suggested question), `npm run build`.

## Screenshots (1440x900, light, dev server with seed data)

- `17-assistant-dock-screens/after-ask.png`: Ask tab with the setup card (no AI key is set on the seed).
- `17-assistant-dock-screens/after-waiting.png`: Waiting tab, empty.

## Questions for review

1. **Greyed Approve and Decline.** The list has no data source yet, so the buttons are only ever seen when suggestions exist. Default built: rendered greyed with "Coming soon" until the approval path ships.
2. **Recent conversations and spend line kept from live.** The drawing has neither. Default built: kept, since they are approved live behaviour.
