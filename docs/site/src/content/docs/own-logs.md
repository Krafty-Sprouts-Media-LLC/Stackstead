---
title: Stackstead's own logs
description: Read what the control server and each server's helper wrote, find a line, follow it live, and download it, with secrets hidden.
---

**What you will do:** read Stackstead's own logs in the dashboard when something about Stackstead itself (not an app) goes wrong: the control server's, and each server's helper's.

## Before you start

- The control server's log is for **instance admins**. A server's helper log is for **owners and admins** of the workspace.
- The helper's log needs the server's helper to be on 1.6.1 or later; an older helper says so.

## Open a log

- **The control server:** open the control server (first in the sidebar's list of servers) and choose its **Logs** tab.
- **A server's helper:** open the server, and choose its **Logs** tab.

## What you should see

Lines in the order they were written. New lines appear as they are written; choose **Pause** to hold the page still, and **Follow** to go on. Use **Find** to show only lines that match. A line has its time; choose one to read the lines around it. When nothing has been written yet, the page says "Nothing written yet. New lines appear here as they are written."

You can pick a time range, switch to **Live**, and download the lines on screen as plain text or as a CSV file.

## Who read it is recorded

Reading the control server's log, or a helper's, is recorded in Activity once it is answered, once an hour for each person and log (Live asks every few seconds). Each download of the lines, as a `.log` or a `.csv` file, is recorded every time, with how many lines. A refused read or download records nothing.

## Secrets are hidden

Passwords, tokens and keys that Stackstead knows are masked before a line reaches your browser, the same way an app's kept output is. The log is served the same way too, so reading it never touches an app's data.

## If it doesn't work

- **"The lines around it could not be read. Try again."** The server was busy or went offline: open the log again once it is online.
- **A server shows no helper log.** The helper there is older than 1.6.1. Update it; helpers update themselves after the control server does.
- **You do not see the Logs tab.** Your role is below the one the log needs (see above).
