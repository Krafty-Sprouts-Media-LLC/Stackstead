# V7: Add an app

Drawing: `redesign/v7/views/add-app.js` (`addAppView`, `addDeployView`) at `#/new/app`, with Happy (`READS.happy` in `redesign/v7/data.js`) for step 2. Styles: `.a-grid`, `.a-sum`, `.a-part`, `.out-box`, `.srv-pick`, `.vrow`, `.sline`, `.kv`, `.go-btn`, `.dsteps`, `.term`, `.sugg` in `redesign/v7/app.css`.

## What changed

- **The page is left-aligned as drawn**, inside the page's own frame: step 1 is 760px at most, step 2 is its sections beside a 280px Summary (sticky on a wide screen, under the sections below 1001px), the first deploy is 720px at most.
- **Where its code is** offers what is built: GitHub and From Dokploy. An image and A Compose file are not built on this page, so they are not drawn; nothing says Coming soon.
- The find box is V7's (`FindBox`, the drawing's magnifier, its hint "Type to find a repository (try hap)"). Each repository is the drawing's line: the GitHub mark, its name in bold, its owner and name in mono, an arrow, 52px high, a fill under the pointer.
- **Step 2**: Read just now with the drawing's ticks; What it is with each part's round icon, mark, line and Memory; Left out, the Stackstead way with each thing the part did, an arrow and where it goes now, on a filled box; Where it runs as the drawn server cards (the chosen one outlined in brand); Its address; What it needs as name and field rows; Decided for you as setting lines; the Summary as the drawn key and value lines and the 44px Deploy button.
- **The first deploy**: the drawn steps (done, running, not yet), the log as the drawn terminal, Cancel while it runs; once live, the heading with its tick, "In 9 s, on test-01.", Open, the address, Add another app, and the To do strip.
- Words brought to the drawing: "No address: it is reached only by its own parts."; an own domain keeps its condition in one line of the drawing's length: "After Deploy its DNS record shows in the app's Addresses; HTTPS is issued once it points at the server."
- **Came from a server** (`?server=`, the drawing's `fromSrv`): step 1 says "For test-01: 1 vCPU, 1 GB." under the lead, from the server list the page already loads. When that server cannot fit the app, Where it runs says so in amber above the cards: "test-01 was chosen, but Happy needs about 256 MB and it has 200 MB. apps-01 is chosen instead." (`pickFirstFit` already fell back, without a word.)
- **No repository called that**: "Share more on GitHub" is back, and opens Settings, GitHub in a new tab (where accounts and the repositories GitHub shares are added; the page already links there for Connect GitHub).
- The repositories stay a list (`ul aria-label="Repositories"`, one `li` each); the find box is `type="search"`.
- New tokens and utilities: `text-go`, `rounded-11`, `leading-add-term`, `grid-cols-add`, `grid-cols-srv`, `grid-cols-out`, `grid-cols-vrow`, `grid-cols-dstep`, `transition-line`, `transition-srv`, `shadow-srv-on`, `shadow-need`. `FindBox` takes a hint and an id.

## Placed by the V7 rules, for the owner to judge live

1. **The Compose file it reads** (#1127): a picker under Read just now, with "Reading …" while another file is read.
2. **Problems met while reading** (#894): amber lines with the warning mark, in the Read just now list.
3. **Only in a profile** (#1278): a section after Left out, each service a card like a left-out part, with Keep it.
4. **A part's Port**, when the repository does not say it, beside its Memory; **Run it as a plain part** and **Leave it out** under a part, as switches.
5. **Its data** (Start empty, Bring it from Dokploy) and **Release step** (#1195): sections after Its address, each a heading and its field.
6. **Needed and Optional** on a variable (#895, #803), with why the app cannot start without it.
7. **Set the same by every part** (#1088): a setting line with its switch, under the variables.
8. **Release step** in the Summary, after Memory; **Its name** under the Summary's lines, before Deploy.
9. **Cancel** (#1005) is the drawn one; what it does is as merged (an app none of which ran is taken back; one that ran stays and does not go live).

## Kept different, with the reason

1. A repository line shows its default branch (and Private) where the drawing shows what it is and when it was pushed: Stackstead keeps neither. A repository already added is not marked "Added", as the list does not know it.
2. A left-out part's lines say what it did and where it goes, not the line of its config the drawing shows above each: the server sends the job and where it goes.
3. Decided for you says On or Off in words, and where to change it later: it is not chosen on this page (#803).
4. Deploy wraps a long variable name inside the button (#803), and the line under it never says "Everything else is ready" while a value is missing (#803). The Summary says "1 still needs you" (the drawing's "1 still need you" is a slip).
5. "test-01 has one CPU, so … is built on apps-01" and "Uploads up to 40 MB on this address" are not built, so not drawn.
6. The deploy steps are the control server's own (Get the code, Build, Start and check, Go live), as on Deployments.
7. Step 1's server line says its vCPU and memory, not what it has free: the free memory Where it runs counts (what the apps on it are set to) comes with the proposal, once a repository is read. Step 1 has only the server list, whose memory in use is a different number, so it would disagree with step 2.
8. The fall-back note says "was chosen", not "was chosen from Home": no page links to Add an app with a server yet. Home's "Empty. Add its first app" could, as the drawing's does; that is a change to Home, left for a follow-up.
9. "Share more on GitHub" opens Settings, GitHub, not the GitHub App's page on github.com: the page does not load the app's name, and Settings, GitHub is where an admin adds an account or changes what it shares.
10. **No server fits** is now amber (`text-warn-ink`), as the drawing's notes are, where it was red before.
11. **Builds are off on the chosen server**: the warning lost its icon, as the drawing's notes have none.
12. "You can give it one later." after "No address" is dropped, as the drawing has only the first sentence.
13. The "It needs about X" note under the server cards is removed: each card says whether it fits and what is left after, as drawn, and the Summary says Memory.

## How it was checked

- `web/e2e/v7/add-app.mjs` in `web/e2e/v7-match.mjs`, at 1536 and 1920, in five states: step 1 (opened from test-01, as Home's "Add its first app" does), Happy read, too small (test-01 has 200 MB free, so apps-01 is chosen and the amber note shows), deploying, and live. The live page is given the drawing's repositories, its reading of Happy as the control server sends a proposal, its servers (test-01 chosen, as drawn), and a deploy of Happy. Every element matches except the differences named in `deliberate`, each with its reason.
- Two heights differ by the font alone: a bold name beside a tag is 1.6px taller, and the To do strip 0.5px, in the bundled Geist Variable than in the drawing's Geist from Google Fonts. The same markup on Home measures 22.6px against 21px on the same machine.
- `tsc -b`, `biome check`, `vitest run` (the step 1 test now checks that no way in says Coming soon; new tests for the server line, the fall-back note, the Repositories list and Share more on GitHub), `npm run build`, gitleaks.
