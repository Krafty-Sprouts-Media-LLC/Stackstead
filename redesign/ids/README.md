# An ID you can see and search for (#2493, and the names of #2491)

A clickable drawing on the app settings one. Sample data only: every ID is made up. Approved by the owner on 2026-12-27, for a later release. Not built yet.

Open `index.html`. Change `ids.js` or `ids.css`, then run `node redesign/ids/build.cjs`.

- Settings, About this app: its ID, with Copy. A part has its own. An ID never changes, also when the app is renamed or moved.
- "What it has on the server": its running copies, files and data, and network, in words, each with the name the server uses.
- Search finds an app, a part, a volume or a deleted app from a whole code or four letters of one.
- A server's disk: the app's name first, the code under it. What a deleted app left keeps the app's name, together, with the day it was deleted.
- What an app runs carries its name as a label, so `docker ps` can list it by name.
